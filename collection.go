package chroma

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// ListByCategory 按类别列出文档
func (c *ChromaClient) ListByCategory(ctx context.Context, category string, limit int, offset int) ([]Document, error) {
	c.logger.Debug("按类别列出文档", String("category", category), Int("limit", limit), Int("offset", offset))

	collectionID := c.getCollectionID()
	url := fmt.Sprintf("%s/api/v2/tenants/%s/databases/%s/collections/%s/get",
		c.baseURL, c.config.Tenant, c.config.Database, collectionID)

	reqData := map[string]interface{}{
		"where":   map[string]interface{}{"category": category},
		"limit":   limit,
		"offset":  offset,
		"include": []string{"documents", "metadatas"},
	}

	var result chromaGetResult
	if err := c.makeRequest(ctx, "POST", url, reqData, &result); err != nil {
		return nil, fmt.Errorf("按类别列出文档失败: %w", err)
	}

	docs := c.convertGetToDocuments(&result)
	c.logger.Info("按类别列出文档成功", String("category", category), Int("count", len(docs)))

	return docs, nil
}

// Count 获取集合中文档总数
func (c *ChromaClient) Count(ctx context.Context) (int, error) {
	if err := c.ensureCollection(ctx); err != nil {
		return 0, fmt.Errorf("确保集合存在失败: %w", err)
	}

	collectionID := c.getCollectionID()
	url := fmt.Sprintf("%s/api/v2/tenants/%s/databases/%s/collections/%s/count",
		c.baseURL, c.config.Tenant, c.config.Database, collectionID)

	var resp interface{}
	if err := c.makeRequest(ctx, "GET", url, nil, &resp); err != nil {
		return 0, fmt.Errorf("获取集合计数失败: %w", err)
	}

	// 尝试直接解析为数字
	if count, ok := resp.(float64); ok {
		c.logger.Debug("获取集合计数成功", Int("count", int(count)))
		return int(count), nil
	}

	// 尝试解析为对象中的count字段
	if respObj, ok := resp.(map[string]interface{}); ok {
		if count, ok := respObj["count"].(float64); ok {
			c.logger.Debug("获取集合计数成功", Int("count", int(count)))
			return int(count), nil
		}
	}

	return 0, nil
}

// Clear 清空集合中的所有文档
func (c *ChromaClient) Clear(ctx context.Context) error {
	c.logger.Info("开始清空集合", String("collection", c.config.CollectionName))

	// 删除并重建集合
	if err := c.DeleteCollection(ctx, c.config.CollectionName); err != nil {
		// 如果集合不存在，忽略错误
		var notFoundErr *ErrCollectionNotFound
		if !errors.As(err, &notFoundErr) && 
		   !strings.Contains(err.Error(), "not found") && 
		   !strings.Contains(strings.ToLower(err.Error()), "404") {
			return fmt.Errorf("删除集合失败: %w", err)
		}
	}

	if err := c.CreateCollection(ctx, c.config.CollectionName); err != nil {
		return fmt.Errorf("重建集合失败: %w", err)
	}

	c.logger.Info("集合清空成功", String("collection", c.config.CollectionName))
	return nil
}

// CreateCollection 创建新集合
func (c *ChromaClient) CreateCollection(ctx context.Context, name string) error {
	c.logger.Debug("创建集合", String("name", name))

	// 验证集合名称
	if err := validateCollectionName(name); err != nil {
		return &ErrInvalidCollectionName{Name: name, Reason: err.Error()}
	}

	url := fmt.Sprintf("%s/api/v2/tenants/%s/databases/%s/collections",
		c.baseURL, c.config.Tenant, c.config.Database)

	reqData := map[string]interface{}{
		"name": name,
		"metadata": map[string]interface{}{
			"description": "Chroma Collection created by modular-chroma",
			"created_by":  "modular-chroma-client",
		},
		"get_or_create": true,
	}

	type CollectionResponse struct {
		ID       string                 `json:"id"`
		Name     string                 `json:"name"`
		Metadata map[string]interface{} `json:"metadata"`
		Tenant   string                 `json:"tenant"`
		Database string                 `json:"database"`
	}
	type CreateCollectionResult struct {
		Collection CollectionResponse `json:"collection"`
		Created    bool               `json:"created"`
	}

	var result CreateCollectionResult
	if err := c.makeRequest(ctx, "POST", url, reqData, &result); err != nil {
		return fmt.Errorf("创建集合失败 '%s': %w", name, err)
	}


	// 缓存集合ID
	c.collectionID = result.Collection.ID
	if c.collectionID == "" {
		// 兼容某些部署：创建成功但不返回collection.id，则通过名称再查询一次
		c.logger.Debug("集合创建成功但未返回ID，尝试通过名称查询", String("name", name))
		if err := c.getCollectionByName(ctx, name); err != nil {
			c.logger.Warn("集合创建成功但通过名称查询失败", String("name", name), Error(err))
			return fmt.Errorf("集合创建成功但未返回ID，且根据名称查询失败: %w", err)
		}
		if c.collectionID == "" {
			return fmt.Errorf("集合创建成功但未返回ID")
		}
	}

	c.logger.Info("集合创建成功", 
		String("name", name), 
		String("id", c.collectionID),
		Bool("created", result.Created))

	return nil
}

// DeleteCollection 删除集合
func (c *ChromaClient) DeleteCollection(ctx context.Context, name string) error {
	c.logger.Debug("删除集合", String("name", name))

	// 先解析集合UUID
	if err := c.getCollectionByName(ctx, name); err != nil {
		var notFoundErr *ErrCollectionNotFound
		if errors.As(err, &notFoundErr) {
			return notFoundErr
		}
		return fmt.Errorf("根据名称获取集合失败: %w", err)
	}

	if c.collectionID == "" {
		return &ErrCollectionNotFound{CollectionName: name}
	}

	// 优先按UUID删除
	urlByID := fmt.Sprintf("%s/api/v2/tenants/%s/databases/%s/collections/%s",
		c.baseURL, c.config.Tenant, c.config.Database, c.collectionID)

	if err := c.makeRequest(ctx, "DELETE", urlByID, nil, nil); err != nil {
		// 404时尝试按名称删除（部分部署支持）
		if strings.Contains(strings.ToLower(err.Error()), "http 404") || 
		   strings.Contains(strings.ToLower(err.Error()), "notfound") {
			
			c.logger.Warn("按UUID删除集合返回404，回退按名称删除",
				String("collection_name", name),
				String("collection_id", c.collectionID))

			urlByName := fmt.Sprintf("%s/api/v2/tenants/%s/databases/%s/collections/%s",
				c.baseURL, c.config.Tenant, c.config.Database, name)

			if err2 := c.makeRequest(ctx, "DELETE", urlByName, nil, nil); err2 != nil {
				if strings.Contains(strings.ToLower(err2.Error()), "http 404") {
					return &ErrCollectionNotFound{CollectionName: name}
				}
				return fmt.Errorf("按名称删除集合失败: %w", err2)
			}

			// 删除成功，清空缓存
			c.collectionID = ""
			c.logger.Info("集合删除成功 (按名称)", String("name", name))
			return nil
		}
		return fmt.Errorf("按UUID删除集合失败: %w", err)
	}

	// 删除成功，清空缓存
	c.collectionID = ""
	c.logger.Info("集合删除成功 (按UUID)", String("name", name), String("id", c.collectionID))
	return nil
}

// ensureCollection 确保集合存在（先确保租户和数据库存在）
func (c *ChromaClient) ensureCollection(ctx context.Context) error {
	// 1. 首先确保租户存在
	if err := c.CreateTenant(ctx, c.config.Tenant); err != nil {
		return fmt.Errorf("确保租户存在失败: %w", err)
	}

	// 2. 然后确保数据库存在
	if err := c.CreateDatabase(ctx, c.config.Tenant, c.config.Database); err != nil {
		return fmt.Errorf("确保数据库存在失败: %w", err)
	}

	// 3. 如果已有缓存的UUID，先验证集合是否存在
	if c.collectionID != "" {
		url := fmt.Sprintf("%s/api/v2/tenants/%s/databases/%s/collections/%s",
			c.baseURL, c.config.Tenant, c.config.Database, c.collectionID)
		
		var collection map[string]interface{}
		if err := c.makeRequest(ctx, "GET", url, nil, &collection); err == nil {
			c.logger.Debug("集合已存在 (缓存UUID)", String("id", c.collectionID))
			return nil
		}
	}

	// 4. 尝试通过名称获取集合
	if err := c.getCollectionByName(ctx, c.config.CollectionName); err != nil {
		var notFoundErr *ErrCollectionNotFound
		if errors.As(err, &notFoundErr) || 
		   strings.Contains(err.Error(), "not found") || 
		   strings.Contains(strings.ToLower(err.Error()), "404") {
			// 集合不存在，创建新集合
			c.logger.Info("集合不存在，创建新集合", String("name", c.config.CollectionName))
			return c.CreateCollection(ctx, c.config.CollectionName)
		}
		return fmt.Errorf("获取集合信息失败: %w", err)
	}

	c.logger.Debug("集合已存在", String("name", c.config.CollectionName), String("id", c.collectionID))
	return nil
}

// getCollectionByName 通过名称获取集合并设置UUID
func (c *ChromaClient) getCollectionByName(ctx context.Context, name string) error {
	// 先尝试：通过名称路径直接获取集合信息
	urlByName := fmt.Sprintf("%s/api/v2/tenants/%s/databases/%s/collections/%s",
		c.baseURL, c.config.Tenant, c.config.Database, name)
	
	var byName map[string]interface{}
	if err := c.makeRequest(ctx, "GET", urlByName, nil, &byName); err == nil {
		// 检查顶层id字段
		if id, ok := byName["id"].(string); ok && id != "" {
			c.collectionID = id
			c.logger.Debug("通过名称获取集合ID成功", String("name", name), String("id", id))
			return nil
		}
		
		// 检查嵌套collection.id字段
		if coll, ok := byName["collection"].(map[string]interface{}); ok {
			if id, ok2 := coll["id"].(string); ok2 && id != "" {
				c.collectionID = id
				c.logger.Debug("通过嵌套结构获取集合ID成功", String("name", name), String("id", id))
				return nil
			}
		}
	}

	// 回退：列出所有集合并按名称匹配
	c.logger.Debug("回退到列表匹配方式获取集合ID", String("name", name))
	
	urlList := fmt.Sprintf("%s/api/v2/tenants/%s/databases/%s/collections",
		c.baseURL, c.config.Tenant, c.config.Database)
	
	var listBody interface{}
	if err := c.makeRequest(ctx, "GET", urlList, nil, &listBody); err != nil {
		return fmt.Errorf("列出集合失败: %w", err)
	}

	// 兼容两种返回格式：
	// 1) 顶层数组 []
	// 2) 包装对象 {"collections": []}
	switch v := listBody.(type) {
	case []interface{}:
		for _, it := range v {
			if m, ok := it.(map[string]interface{}); ok {
				if m["name"] == name {
					if id, ok := m["id"].(string); ok && id != "" {
						c.collectionID = id
						c.logger.Debug("通过列表匹配获取集合ID成功", String("name", name), String("id", id))
						return nil
					}
				}
			}
		}
	case map[string]interface{}:
		if arr, ok := v["collections"].([]interface{}); ok {
			for _, it := range arr {
				if m, ok2 := it.(map[string]interface{}); ok2 {
					if m["name"] == name {
						if id, ok3 := m["id"].(string); ok3 && id != "" {
							c.collectionID = id
							c.logger.Debug("通过包装列表匹配获取集合ID成功", String("name", name), String("id", id))
							return nil
						}
					}
				}
			}
		}
	}

	return &ErrCollectionNotFound{CollectionName: name}
}

// convertGetToDocuments 将get结果转换为文档列表
func (c *ChromaClient) convertGetToDocuments(result *chromaGetResult) []Document {
	if len(result.IDs) == 0 {
		return []Document{}
	}

	docs := make([]Document, 0, len(result.IDs))
	for i, id := range result.IDs {
		doc := c.convertToDocument(id, result.Documents[i], result.Metadatas[i])
		docs = append(docs, doc)
	}

	return docs
}