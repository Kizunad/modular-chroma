package chroma

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Kizunad/modular-embedder"
)

// ChromaClient Chroma v2 API 客户端实现
type ChromaClient struct {
	config       Config
	embedder     embedder.Embedder // GitHub embedder 实例
	httpClient   *http.Client
	baseURL      string
	collectionID string // 缓存的集合UUID
	logger       *Logger
}

// chromaDocument Chroma API 文档格式
type chromaDocument struct {
	IDs        []string                 `json:"ids"`
	Documents  []string                 `json:"documents"`
	Metadatas  []map[string]interface{} `json:"metadatas"`
	Embeddings [][]float32              `json:"embeddings,omitempty"`
}

// chromaQueryResult Chroma 查询结果格式
type chromaQueryResult struct {
	IDs       [][]string                 `json:"ids"`
	Distances [][]float32                `json:"distances"`
	Documents [][]string                 `json:"documents"`
	Metadatas [][]map[string]interface{} `json:"metadatas"`
}

// chromaGetResult Chroma 获取结果格式
type chromaGetResult struct {
	IDs        []string                 `json:"ids"`
	Documents  []string                 `json:"documents"`
	Metadatas  []map[string]interface{} `json:"metadatas"`
	Embeddings [][]float32              `json:"embeddings,omitempty"`
}

// NewChromaClient 创建新的 Chroma 客户端
func NewChromaClient(config Config, emb embedder.Embedder) (VectorStore, error) {
	if emb == nil {
		return nil, &ErrEmbedderRequired{}
	}

	logger := NewLogger("chroma-client")

	client := &ChromaClient{
		config:   config,
		embedder: emb,
		httpClient: &http.Client{
			Timeout: config.Timeout,
		},
		baseURL: fmt.Sprintf("http://%s:%d", config.Host, config.Port),
		logger:  logger,
	}

	// 健康检查
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := client.Health(ctx); err != nil {
		return nil, fmt.Errorf("Chroma 连接失败: %w", err)
	}

	// 确保集合存在
	if err := client.ensureCollection(ctx); err != nil {
		return nil, fmt.Errorf("确保集合存在失败: %w", err)
	}

	logger.Info("Chroma客户端初始化成功",
		String("host", config.Host),
		Int("port", config.Port),
		String("collection", config.CollectionName),
		String("embedder_model", emb.GetModel()))

	return client, nil
}

// Store 存储文档 (upsert)
func (c *ChromaClient) Store(ctx context.Context, docs []Document) error {
	if len(docs) == 0 {
		return nil
	}

	c.logger.Debug("开始存储文档", Int("count", len(docs)))

	chromaDocs := &chromaDocument{
		IDs:       make([]string, len(docs)),
		Documents: make([]string, len(docs)),
		Metadatas: make([]map[string]interface{}, len(docs)),
	}

	// 收集需要嵌入的文本
	var textsToEmbed []string
	var embedIndices []int

	for i, doc := range docs {
		chromaDocs.IDs[i] = doc.ID
		chromaDocs.Documents[i] = doc.Content

		// 构建元数据
		metadata := make(map[string]interface{})
		for k, v := range doc.Metadata {
			metadata[k] = v
		}
		metadata["category"] = doc.Category
		metadata["created_at"] = doc.CreatedAt.Unix()
		metadata["updated_at"] = doc.UpdatedAt.Unix()
		chromaDocs.Metadatas[i] = metadata

		// 检查是否需要生成嵌入
		if len(doc.Embedding) == 0 {
			textsToEmbed = append(textsToEmbed, doc.Content)
			embedIndices = append(embedIndices, i)
		}
	}

	// 使用 GitHub embedder 生成嵌入向量
	if len(textsToEmbed) > 0 {
		c.logger.Debug("使用GitHub embedder生成嵌入向量", Int("count", len(textsToEmbed)))
		
		embeddings, err := c.embedder.Embed(ctx, textsToEmbed)
		if err != nil {
			return fmt.Errorf("GitHub embedder 生成嵌入失败: %w", err)
		}

		chromaDocs.Embeddings = make([][]float32, len(docs))
		for i, embedding := range embeddings {
			docIndex := embedIndices[i]
			chromaDocs.Embeddings[docIndex] = embedding
		}

		// 填充预存在的嵌入
		for i, doc := range docs {
			if len(doc.Embedding) > 0 {
				chromaDocs.Embeddings[i] = doc.Embedding
			}
		}
	}

	// 发送到 Chroma
	collectionID := c.getCollectionID()
	url := fmt.Sprintf("%s/api/v2/tenants/%s/databases/%s/collections/%s/upsert",
		c.baseURL, c.config.Tenant, c.config.Database, collectionID)

	if err := c.makeRequest(ctx, "POST", url, chromaDocs, nil); err != nil {
		return fmt.Errorf("存储文档到Chroma失败: %w", err)
	}

	c.logger.Info("文档存储成功", Int("count", len(docs)))
	return nil
}

// Search 搜索文档
func (c *ChromaClient) Search(ctx context.Context, query string, limit int) (*SearchResult, error) {
	return c.SearchWithFilter(ctx, query, nil, limit)
}

// SearchWithFilter 带过滤条件的搜索
func (c *ChromaClient) SearchWithFilter(ctx context.Context, query string, filters map[string]interface{}, limit int) (*SearchResult, error) {
	startTime := time.Now()

	c.logger.Debug("开始搜索", String("query", query), Int("limit", limit))

	// 使用 GitHub embedder 生成查询向量
	queryEmbedding, err := c.embedder.EmbedSingle(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("GitHub embedder 查询嵌入失败: %w", err)
	}

	// 构建查询请求
	queryReq := map[string]interface{}{
		"query_embeddings": [][]float32{queryEmbedding},
		"n_results":        limit,
		"include":          []string{"documents", "metadatas", "distances"},
	}
	if len(filters) > 0 {
		queryReq["where"] = filters
	}

	// 发送查询请求
	collectionID := c.getCollectionID()
	url := fmt.Sprintf("%s/api/v2/tenants/%s/databases/%s/collections/%s/query",
		c.baseURL, c.config.Tenant, c.config.Database, collectionID)

	var result chromaQueryResult
	if err := c.makeRequest(ctx, "POST", url, queryReq, &result); err != nil {
		return nil, fmt.Errorf("Chroma查询失败: %w", err)
	}

	searchTime := time.Since(startTime)
	searchResult := c.convertSearchResult(&result, query, searchTime)

	c.logger.Info("搜索完成",
		String("query", query),
		Int("results", len(searchResult.Documents)),
		Float32("time_ms", float32(searchTime.Nanoseconds())/1e6))

	return searchResult, nil
}

// Get 根据ID获取文档
func (c *ChromaClient) Get(ctx context.Context, id string) (*Document, error) {
	c.logger.Debug("获取文档", String("id", id))

	collectionID := c.getCollectionID()
	url := fmt.Sprintf("%s/api/v2/tenants/%s/databases/%s/collections/%s/get",
		c.baseURL, c.config.Tenant, c.config.Database, collectionID)

	reqData := map[string]interface{}{
		"ids":     []string{id},
		"include": []string{"documents", "metadatas"},
	}

	var result chromaGetResult
	if err := c.makeRequest(ctx, "POST", url, reqData, &result); err != nil {
		return nil, fmt.Errorf("获取文档失败: %w", err)
	}

	if len(result.IDs) == 0 {
		return nil, fmt.Errorf("文档不存在: %s", id)
	}

	doc := c.convertToDocument(result.IDs[0], result.Documents[0], result.Metadatas[0])
	c.logger.Debug("文档获取成功", String("id", id))
	
	return &doc, nil
}

// Delete 删除文档
func (c *ChromaClient) Delete(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}

	c.logger.Debug("删除文档", Int("count", len(ids)))

	collectionID := c.getCollectionID()
	url := fmt.Sprintf("%s/api/v2/tenants/%s/databases/%s/collections/%s/delete",
		c.baseURL, c.config.Tenant, c.config.Database, collectionID)

	reqData := map[string]interface{}{"ids": ids}

	if err := c.makeRequest(ctx, "POST", url, reqData, nil); err != nil {
		return fmt.Errorf("删除文档失败: %w", err)
	}

	c.logger.Info("文档删除成功", Int("count", len(ids)))
	return nil
}

// Update 更新文档
func (c *ChromaClient) Update(ctx context.Context, docs []Document) error {
	if len(docs) == 0 {
		return nil
	}

	c.logger.Debug("更新文档", Int("count", len(docs)))

	chromaDocs := &chromaDocument{
		IDs:       make([]string, len(docs)),
		Documents: make([]string, len(docs)),
		Metadatas: make([]map[string]interface{}, len(docs)),
	}

	// 收集需要嵌入的文本
	var textsToEmbed []string
	var embedIndices []int

	for i, doc := range docs {
		chromaDocs.IDs[i] = doc.ID
		chromaDocs.Documents[i] = doc.Content

		metadata := make(map[string]interface{})
		for k, v := range doc.Metadata {
			metadata[k] = v
		}
		metadata["category"] = doc.Category
		metadata["updated_at"] = time.Now().Unix()
		chromaDocs.Metadatas[i] = metadata

		if len(doc.Embedding) == 0 {
			textsToEmbed = append(textsToEmbed, doc.Content)
			embedIndices = append(embedIndices, i)
		}
	}

	// 生成嵌入向量
	if len(textsToEmbed) > 0 {
		embeddings, err := c.embedder.Embed(ctx, textsToEmbed)
		if err != nil {
			return fmt.Errorf("GitHub embedder 生成嵌入失败: %w", err)
		}

		chromaDocs.Embeddings = make([][]float32, len(docs))
		for i, embedding := range embeddings {
			docIndex := embedIndices[i]
			chromaDocs.Embeddings[docIndex] = embedding
		}

		for i, doc := range docs {
			if len(doc.Embedding) > 0 {
				chromaDocs.Embeddings[i] = doc.Embedding
			}
		}
	}

	collectionID := c.getCollectionID()
	url := fmt.Sprintf("%s/api/v2/tenants/%s/databases/%s/collections/%s/update",
		c.baseURL, c.config.Tenant, c.config.Database, collectionID)

	if err := c.makeRequest(ctx, "POST", url, chromaDocs, nil); err != nil {
		return fmt.Errorf("更新文档失败: %w", err)
	}

	c.logger.Info("文档更新成功", Int("count", len(docs)))
	return nil
}

// Health 健康检查
func (c *ChromaClient) Health(ctx context.Context) error {
	url := fmt.Sprintf("%s/api/v2/heartbeat", c.baseURL)
	
	if err := c.makeRequest(ctx, "GET", url, nil, nil); err != nil {
		return fmt.Errorf("Chroma健康检查失败: %w", err)
	}

	// 同时检查 GitHub embedder 健康状态
	if err := c.embedder.Health(ctx); err != nil {
		return fmt.Errorf("GitHub embedder健康检查失败: %w", err)
	}

	return nil
}

// CreateTenant 创建租户
func (c *ChromaClient) CreateTenant(ctx context.Context, tenant string) error {
	c.logger.Debug("创建租户", String("tenant", tenant))
	
	url := fmt.Sprintf("%s/api/v2/tenants", c.baseURL)
	
	reqData := map[string]interface{}{
		"name": tenant,
	}
	
	if err := c.makeRequest(ctx, "POST", url, reqData, nil); err != nil {
		// 如果租户已存在，忽略错误
		if strings.Contains(strings.ToLower(err.Error()), "already exists") || 
		   strings.Contains(strings.ToLower(err.Error()), "409") {
			c.logger.Debug("租户已存在", String("tenant", tenant))
			return nil
		}
		return fmt.Errorf("创建租户失败 '%s': %w", tenant, err)
	}
	
	c.logger.Info("租户创建成功", String("tenant", tenant))
	return nil
}

// CreateDatabase 创建数据库
func (c *ChromaClient) CreateDatabase(ctx context.Context, tenant, database string) error {
	c.logger.Debug("创建数据库", String("tenant", tenant), String("database", database))
	
	url := fmt.Sprintf("%s/api/v2/tenants/%s/databases", c.baseURL, tenant)
	
	reqData := map[string]interface{}{
		"name": database,
	}
	
	if err := c.makeRequest(ctx, "POST", url, reqData, nil); err != nil {
		// 如果数据库已存在，忽略错误
		if strings.Contains(strings.ToLower(err.Error()), "already exists") || 
		   strings.Contains(strings.ToLower(err.Error()), "409") {
			c.logger.Debug("数据库已存在", String("tenant", tenant), String("database", database))
			return nil
		}
		return fmt.Errorf("创建数据库失败 '%s/%s': %w", tenant, database, err)
	}
	
	c.logger.Info("数据库创建成功", String("tenant", tenant), String("database", database))
	return nil
}

// ListDatabases 列出租户下的所有数据库
func (c *ChromaClient) ListDatabases(ctx context.Context, tenant string) ([]string, error) {
	c.logger.Debug("列出数据库", String("tenant", tenant))
	
	url := fmt.Sprintf("%s/api/v2/tenants/%s/databases", c.baseURL, tenant)
	
	var response []map[string]interface{}
	if err := c.makeRequest(ctx, "GET", url, nil, &response); err != nil {
		return nil, fmt.Errorf("列出数据库失败 '%s': %w", tenant, err)
	}
	
	databases := make([]string, len(response))
	for i, db := range response {
		if name, ok := db["name"].(string); ok {
			databases[i] = name
		}
	}
	
	c.logger.Debug("数据库列表获取成功", String("tenant", tenant), Int("count", len(databases)))
	return databases, nil
}

// Close 关闭连接
func (c *ChromaClient) Close() error {
	c.httpClient.CloseIdleConnections()
	c.logger.Debug("Chroma客户端连接已关闭")
	return nil
}

// getCollectionID 获取集合ID (优先缓存的UUID)
func (c *ChromaClient) getCollectionID() string {
	if c.collectionID != "" {
		return c.collectionID
	}
	if c.config.CollectionID != "" {
		return c.config.CollectionID
	}
	return c.config.CollectionName
}

// makeRequest 发送HTTP请求
func (c *ChromaClient) makeRequest(ctx context.Context, method, url string, reqData interface{}, respData interface{}) error {
	var reqBody io.Reader
	if reqData != nil {
		jsonData, err := json.Marshal(reqData)
		if err != nil {
			return fmt.Errorf("请求序列化失败: %w", err)
		}
		reqBody = bytes.NewReader(jsonData)
	}

	req, err := http.NewRequestWithContext(ctx, method, url, reqBody)
	if err != nil {
		return fmt.Errorf("创建请求失败: %w", err)
	}

	if reqData != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("请求失败: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 400 {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(bodyBytes))
	}

	if respData != nil {
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			return fmt.Errorf("读取响应体失败: %w", err)
		}
		if err := json.Unmarshal(body, respData); err != nil {
			return fmt.Errorf("响应解析失败: %w", err)
		}
	}

	return nil
}

// convertSearchResult 转换搜索结果
func (c *ChromaClient) convertSearchResult(result *chromaQueryResult, query string, searchTime time.Duration) *SearchResult {
	if len(result.IDs) == 0 || len(result.IDs[0]) == 0 {
		return &SearchResult{
			Documents:  []Document{},
			Query:      query,
			TotalCount: 0,
			SearchTime: searchTime,
		}
	}

	docs := make([]Document, 0, len(result.IDs[0]))
	for i, id := range result.IDs[0] {
		doc := c.convertToDocument(id, result.Documents[0][i], result.Metadatas[0][i])
		
		// 设置相似度分数 (余弦距离转相似度)
		if len(result.Distances) > 0 && len(result.Distances[0]) > i {
			doc.Score = 1.0 - result.Distances[0][i]
		}
		
		docs = append(docs, doc)
	}

	return &SearchResult{
		Documents:  docs,
		Query:      query,
		TotalCount: len(docs),
		SearchTime: searchTime,
	}
}

// convertToDocument 转换单个文档
func (c *ChromaClient) convertToDocument(id, content string, metadata map[string]interface{}) Document {
	doc := Document{
		ID:       id,
		Content:  content,
		Metadata: make(map[string]interface{}),
	}

	for k, v := range metadata {
		switch k {
		case "category":
			if str, ok := v.(string); ok {
				doc.Category = str
			}
		case "created_at":
			if ts, ok := v.(float64); ok {
				doc.CreatedAt = time.Unix(int64(ts), 0)
			}
		case "updated_at":
			if ts, ok := v.(float64); ok {
				doc.UpdatedAt = time.Unix(int64(ts), 0)
			}
		default:
			doc.Metadata[k] = v
		}
	}

	return doc
}