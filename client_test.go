package chroma

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// mockEmbedder 用于测试的模拟嵌入器实现
type mockEmbedder struct {
	dim int
}

func (m *mockEmbedder) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	results := make([][]float32, len(texts))
	for i, text := range texts {
		results[i] = hashToVec(text, m.dim)
	}
	return results, nil
}

func (m *mockEmbedder) EmbedSingle(ctx context.Context, text string) ([]float32, error) {
	return hashToVec(text, m.dim), nil
}

func (m *mockEmbedder) BatchEmbed(ctx context.Context, texts []string, batchSize int) ([][]float32, error) {
	results := make([][]float32, len(texts))
	for i, text := range texts {
		results[i] = hashToVec(text, m.dim)
	}
	return results, nil
}

func (m *mockEmbedder) GetDimension() int {
	return m.dim
}

func (m *mockEmbedder) GetModel() string {
	return "mock-embedder-v1.0"
}

func (m *mockEmbedder) Health(ctx context.Context) error {
	return nil
}

// hashToVec 将字符串哈希转换为向量
func hashToVec(s string, dim int) []float32 {
	v := make([]float32, dim)
	var a, b uint32 = 2166136261, 16777619 // FNV-1a basis & prime
	for i, r := range s {
		a ^= uint32(r)
		a *= b
		v[i%dim] += float32((a%1000)) / 1000.0 // 0..0.999
	}
	return v
}

// createTestDocument 创建测试文档
func createTestDocument(id, content, category string, metadata map[string]interface{}) Document {
	if metadata == nil {
		metadata = make(map[string]interface{})
	}
	return Document{
		ID:        id,
		Content:   content,
		Metadata:  metadata,
		Category:  category,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
}

// createMockChromaServer 创建模拟的Chroma服务器
func createMockChromaServer(t *testing.T) *httptest.Server {
	collections := make(map[string]map[string]interface{})
	documents := make(map[string]map[string]chromaGetResult)
	tenants := make(map[string]bool)
	databases := make(map[string][]string) // tenant -> []database

	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		// 健康检查
		if strings.Contains(r.URL.Path, "/heartbeat") {
			w.WriteHeader(http.StatusOK)
			fmt.Fprint(w, `{"status":"ok"}`)
			return
		}

		// 租户管理
		if strings.HasSuffix(r.URL.Path, "/tenants") {
			switch r.Method {
			case "POST":
				var reqData map[string]interface{}
				json.NewDecoder(r.Body).Decode(&reqData)
				tenantName := reqData["name"].(string)
				tenants[tenantName] = true
				w.WriteHeader(http.StatusOK)
				fmt.Fprint(w, `{"success":true}`)
				return
			}
		}

		// 数据库管理 (但排除集合相关的URL)
		if strings.Contains(r.URL.Path, "/tenants/") && strings.Contains(r.URL.Path, "/databases") && !strings.Contains(r.URL.Path, "/collections") {
			pathParts := strings.Split(r.URL.Path, "/")
			var tenantName string
			for i, part := range pathParts {
				if part == "tenants" && i+1 < len(pathParts) {
					tenantName = pathParts[i+1]
					break
				}
			}

			switch r.Method {
			case "POST":
				// 创建数据库
				var reqData map[string]interface{}
				json.NewDecoder(r.Body).Decode(&reqData)
				dbName := reqData["name"].(string)
				
				if databases[tenantName] == nil {
					databases[tenantName] = []string{}
				}
				databases[tenantName] = append(databases[tenantName], dbName)
				
				w.WriteHeader(http.StatusOK)
				fmt.Fprint(w, `{"success":true}`)
				return
			case "GET":
				// 列出数据库
				dbs := databases[tenantName]
				if dbs == nil {
					dbs = []string{}
				}
				
				result := make([]map[string]interface{}, len(dbs))
				for i, db := range dbs {
					result[i] = map[string]interface{}{"name": db}
				}
				
				json.NewEncoder(w).Encode(result)
				return
			}
		}

		// 集合操作
		if strings.Contains(r.URL.Path, "/collections") {
			switch r.Method {
			case "POST":
				if strings.HasSuffix(r.URL.Path, "/collections") {
					// 创建集合
					var reqData map[string]interface{}
					json.NewDecoder(r.Body).Decode(&reqData)
					
					collectionName := reqData["name"].(string)
					collectionID := fmt.Sprintf("col_%s_%d", collectionName, time.Now().UnixNano())
					
					collection := map[string]interface{}{
						"id":       collectionID,
						"name":     collectionName,
						"metadata": reqData["metadata"],
						"tenant":   "default_tenant",
						"database": "default_database",
					}
					// 存储集合，只使用ID作为主要key
					collections[collectionID] = collection

					response := map[string]interface{}{
						"collection": collection,
						"created":    true,
					}
					
					json.NewEncoder(w).Encode(response)
					return
				} else if strings.Contains(r.URL.Path, "/upsert") {
					// 存储文档
					parts := strings.Split(r.URL.Path, "/")
					collectionID := parts[len(parts)-2]

					var reqData chromaDocument
					json.NewDecoder(r.Body).Decode(&reqData)

					if documents[collectionID] == nil {
						documents[collectionID] = make(map[string]chromaGetResult)
					}

					// 存储每个文档
					for i, id := range reqData.IDs {
						documents[collectionID][id] = chromaGetResult{
							IDs:        []string{id},
							Documents:  []string{reqData.Documents[i]},
							Metadatas:  []map[string]interface{}{reqData.Metadatas[i]},
							Embeddings: [][]float32{reqData.Embeddings[i]},
						}
					}

					w.WriteHeader(http.StatusOK)
					fmt.Fprint(w, `{"success":true}`)
					return
				} else if strings.Contains(r.URL.Path, "/query") {
					// 查询文档
					parts := strings.Split(r.URL.Path, "/")
					collectionID := parts[len(parts)-2]

					result := chromaQueryResult{
						IDs:       [][]string{},
						Distances: [][]float32{},
						Documents: [][]string{},
						Metadatas: [][]map[string]interface{}{},
					}

					if docs, exists := documents[collectionID]; exists {
						var ids []string
						var distances []float32
						var docContents []string
						var metadatas []map[string]interface{}

						for id, doc := range docs {
							ids = append(ids, id)
							distances = append(distances, 0.1) // 模拟距离
							docContents = append(docContents, doc.Documents[0])
							metadatas = append(metadatas, doc.Metadatas[0])
						}

						result.IDs = [][]string{ids}
						result.Distances = [][]float32{distances}
						result.Documents = [][]string{docContents}
						result.Metadatas = [][]map[string]interface{}{metadatas}
					}

					json.NewEncoder(w).Encode(result)
					return
				} else if strings.Contains(r.URL.Path, "/get") {
					// 获取文档
					parts := strings.Split(r.URL.Path, "/")
					collectionID := parts[len(parts)-2]

					var reqData map[string]interface{}
					json.NewDecoder(r.Body).Decode(&reqData)

					result := chromaGetResult{
						IDs:       []string{},
						Documents: []string{},
						Metadatas: []map[string]interface{}{},
					}

					if docs, exists := documents[collectionID]; exists {
						// 如果有where条件（按类别过滤）
						if where, ok := reqData["where"].(map[string]interface{}); ok {
							if category, ok := where["category"].(string); ok {
								// 按类别过滤
								for id, doc := range docs {
									if doc.Metadatas[0]["category"] == category {
										result.IDs = append(result.IDs, id)
										result.Documents = append(result.Documents, doc.Documents[0])
										result.Metadatas = append(result.Metadatas, doc.Metadatas[0])
									}
								}
							}
						} else if ids, ok := reqData["ids"].([]interface{}); ok {
							// 按ID获取
							for _, idInterface := range ids {
								if id, ok := idInterface.(string); ok {
									if doc, exists := docs[id]; exists {
										result.IDs = append(result.IDs, doc.IDs...)
										result.Documents = append(result.Documents, doc.Documents...)
										result.Metadatas = append(result.Metadatas, doc.Metadatas...)
									}
								}
							}
						}
					}

					json.NewEncoder(w).Encode(result)
					return
				}

			case "GET":
				// 优先处理count请求
				if strings.Contains(r.URL.Path, "/count") {
					parts := strings.Split(r.URL.Path, "/")
					collectionID := parts[len(parts)-2]
					
					count := 0
					if docs, exists := documents[collectionID]; exists {
						count = len(docs)
					}
					
					response := map[string]interface{}{"count": count}
					json.NewEncoder(w).Encode(response)
					return
				} else if strings.HasSuffix(r.URL.Path, "/collections") {
					// 列出集合
					var collectionList []map[string]interface{}
					for collectionID, collection := range collections {
						// 只添加有效的集合（避免重复）
						if collection["id"] == collectionID {
							collectionList = append(collectionList, collection)
						}
					}
					json.NewEncoder(w).Encode(collectionList)
					return
				} else {
					// 获取单个集合 - 支持按名称或ID获取
					parts := strings.Split(r.URL.Path, "/")
					collectionIdentifier := parts[len(parts)-1]

					// 先尝试按ID查找
					if collection, exists := collections[collectionIdentifier]; exists {
						json.NewEncoder(w).Encode(collection)
						return
					}

					// 然后按名称查找
					for _, collection := range collections {
						if collection["name"] == collectionIdentifier {
							json.NewEncoder(w).Encode(collection)
							return
						}
					}
					
					// 如果没找到，返回404
					w.WriteHeader(http.StatusNotFound)
					fmt.Fprint(w, `{"error":"collection not found"}`)
					return
				}
				

			case "DELETE":
				// 删除集合
				parts := strings.Split(r.URL.Path, "/")
				collectionID := parts[len(parts)-1]
				
				delete(collections, collectionID)
				delete(documents, collectionID)
				
				w.WriteHeader(http.StatusOK)
				return
			}
		}


		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"error":"not found"}`)
	}))
}

func TestNewChromaClient(t *testing.T) {
	mockServer := createMockChromaServer(t)
	defer mockServer.Close()

	serverURL := strings.Replace(mockServer.URL, "http://", "", 1)
	parts := strings.Split(serverURL, ":")
	host := parts[0]
	port := 0
	fmt.Sscanf(parts[1], "%d", &port)

	config := Config{
		Host:           host,
		Port:           port,
		CollectionName: "test_collection",
		Tenant:         "default_tenant",
		Database:       "default_database",
		Timeout:        10 * time.Second,
	}

	embedder := &mockEmbedder{dim: 16}

	client, err := NewChromaClient(config, embedder)
	if err != nil {
		t.Fatalf("创建Chroma客户端失败: %v", err)
	}

	if client == nil {
		t.Fatal("客户端为空")
	}

	defer client.Close()
}

func TestNewChromaClient_WithoutEmbedder(t *testing.T) {
	config := DefaultConfig
	
	_, err := NewChromaClient(config, nil)
	if err == nil {
		t.Fatal("期望创建客户端时因缺少embedder而失败")
	}

	var embedderErr *ErrEmbedderRequired
	if !strings.Contains(err.Error(), "embedder") {
		t.Fatalf("期望ErrEmbedderRequired错误, 实际: %v", err)
	}
	_ = embedderErr
}

func TestChromaClient_Store(t *testing.T) {
	mockServer := createMockChromaServer(t)
	defer mockServer.Close()

	client := createTestClient(t, mockServer)
	defer client.Close()

	ctx := context.Background()
	
	docs := []Document{
		createTestDocument("doc1", "这是第一个文档", "category1", map[string]interface{}{"type": "test"}),
		createTestDocument("doc2", "这是第二个文档", "category2", map[string]interface{}{"type": "test"}),
	}

	err := client.Store(ctx, docs)
	if err != nil {
		t.Fatalf("存储文档失败: %v", err)
	}
}

func TestChromaClient_Get(t *testing.T) {
	mockServer := createMockChromaServer(t)
	defer mockServer.Close()

	client := createTestClient(t, mockServer)
	defer client.Close()

	ctx := context.Background()
	
	// 先存储一个文档
	docs := []Document{
		createTestDocument("doc1", "测试文档内容", "test_category", map[string]interface{}{"author": "test"}),
	}
	
	err := client.Store(ctx, docs)
	if err != nil {
		t.Fatalf("存储文档失败: %v", err)
	}

	// 获取文档
	doc, err := client.Get(ctx, "doc1")
	if err != nil {
		t.Fatalf("获取文档失败: %v", err)
	}

	if doc.ID != "doc1" {
		t.Fatalf("文档ID不匹配, 期望: doc1, 实际: %s", doc.ID)
	}
	
	if doc.Content != "测试文档内容" {
		t.Fatalf("文档内容不匹配, 期望: 测试文档内容, 实际: %s", doc.Content)
	}
}

func TestChromaClient_Search(t *testing.T) {
	mockServer := createMockChromaServer(t)
	defer mockServer.Close()

	client := createTestClient(t, mockServer)
	defer client.Close()

	ctx := context.Background()
	
	// 存储测试文档
	docs := []Document{
		createTestDocument("doc1", "关于人工智能的文档", "AI", map[string]interface{}{"topic": "technology"}),
		createTestDocument("doc2", "机器学习入门指南", "ML", map[string]interface{}{"topic": "technology"}),
	}
	
	err := client.Store(ctx, docs)
	if err != nil {
		t.Fatalf("存储文档失败: %v", err)
	}

	// 搜索
	result, err := client.Search(ctx, "人工智能", 5)
	if err != nil {
		t.Fatalf("搜索失败: %v", err)
	}

	if result == nil {
		t.Fatal("搜索结果为空")
	}

	if result.Query != "人工智能" {
		t.Fatalf("查询字符串不匹配, 期望: 人工智能, 实际: %s", result.Query)
	}
}

func TestChromaClient_Count(t *testing.T) {
	mockServer := createMockChromaServer(t)
	defer mockServer.Close()

	client := createTestClient(t, mockServer)
	defer client.Close()

	ctx := context.Background()
	
	// 初始计数应该为0
	count, err := client.Count(ctx)
	if err != nil {
		t.Fatalf("获取计数失败: %v", err)
	}
	
	if count != 0 {
		t.Fatalf("初始计数应为0, 实际: %d", count)
	}

	// 存储文档后重新计数
	docs := []Document{
		createTestDocument("doc1", "文档1", "cat1", nil),
		createTestDocument("doc2", "文档2", "cat2", nil),
	}
	
	err = client.Store(ctx, docs)
	if err != nil {
		t.Fatalf("存储文档失败: %v", err)
	}

	count, err = client.Count(ctx)
	if err != nil {
		t.Fatalf("获取计数失败: %v", err)
	}
	
	if count != 2 {
		t.Fatalf("存储后计数应为2, 实际: %d", count)
	}
}

func TestChromaClient_Health(t *testing.T) {
	mockServer := createMockChromaServer(t)
	defer mockServer.Close()

	client := createTestClient(t, mockServer)
	defer client.Close()

	ctx := context.Background()
	
	err := client.Health(ctx)
	if err != nil {
		t.Fatalf("健康检查失败: %v", err)
	}
}

func TestChromaClient_CreateAndDeleteCollection(t *testing.T) {
	mockServer := createMockChromaServer(t)
	defer mockServer.Close()

	client := createTestClient(t, mockServer)
	defer client.Close()

	ctx := context.Background()
	collectionName := "test_new_collection"
	
	// 创建集合
	err := client.CreateCollection(ctx, collectionName)
	if err != nil {
		t.Fatalf("创建集合失败: %v", err)
	}

	// 删除集合
	err = client.DeleteCollection(ctx, collectionName)
	if err != nil {
		t.Fatalf("删除集合失败: %v", err)
	}
}

func TestChromaClient_DatabaseManagement(t *testing.T) {
	mockServer := createMockChromaServer(t)
	defer mockServer.Close()

	client := createTestClient(t, mockServer)
	defer client.Close()

	ctx := context.Background()
	
	// 创建租户
	err := client.CreateTenant(ctx, "test_tenant")
	if err != nil {
		t.Fatalf("创建租户失败: %v", err)
	}

	// 创建数据库
	err = client.CreateDatabase(ctx, "test_tenant", "test_database")
	if err != nil {
		t.Fatalf("创建数据库失败: %v", err)
	}

	// 列出数据库（这里返回空列表，因为mock服务器没有实现完整的数据库管理）
	databases, err := client.ListDatabases(ctx, "test_tenant")
	if err != nil {
		t.Fatalf("列出数据库失败: %v", err)
	}
	
	if databases == nil {
		t.Fatal("数据库列表不应为nil")
	}
}

func TestChromaClient_ListByCategory(t *testing.T) {
	mockServer := createMockChromaServer(t)
	defer mockServer.Close()

	client := createTestClient(t, mockServer)
	defer client.Close()

	ctx := context.Background()
	
	// 存储不同类别的文档
	docs := []Document{
		createTestDocument("doc1", "技术文档1", "技术", nil),
		createTestDocument("doc2", "技术文档2", "技术", nil),
		createTestDocument("doc3", "商业文档1", "商业", nil),
	}
	
	err := client.Store(ctx, docs)
	if err != nil {
		t.Fatalf("存储文档失败: %v", err)
	}

	// 按类别列出文档
	techDocs, err := client.ListByCategory(ctx, "技术", 10, 0)
	if err != nil {
		t.Fatalf("按类别列出文档失败: %v", err)
	}

	if len(techDocs) != 2 {
		t.Fatalf("技术类别文档数量不正确, 期望: 2, 实际: %d", len(techDocs))
	}

	for _, doc := range techDocs {
		if doc.Category != "技术" {
			t.Fatalf("文档类别不正确, 期望: 技术, 实际: %s", doc.Category)
		}
	}
}

// createTestClient 创建测试客户端
func createTestClient(t *testing.T, mockServer *httptest.Server) *ChromaClient {
	serverURL := strings.Replace(mockServer.URL, "http://", "", 1)
	parts := strings.Split(serverURL, ":")
	host := parts[0]
	port := 0
	fmt.Sscanf(parts[1], "%d", &port)

	config := Config{
		Host:           host,
		Port:           port,
		CollectionName: "test_collection",
		Tenant:         "default_tenant",
		Database:       "default_database",
		Timeout:        10 * time.Second,
	}

	embedder := &mockEmbedder{dim: 16}

	client, err := NewChromaClient(config, embedder)
	if err != nil {
		t.Fatalf("创建测试客户端失败: %v", err)
	}

	return client.(*ChromaClient)
}