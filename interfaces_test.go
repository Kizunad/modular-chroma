package chroma

import (
	"testing"
	"time"
)

func TestDocument_Structure(t *testing.T) {
	now := time.Now()
	metadata := map[string]interface{}{
		"author": "test",
		"version": 1,
	}
	
	doc := Document{
		ID:        "test-id",
		Content:   "测试文档内容",
		Embedding: []float32{0.1, 0.2, 0.3},
		Metadata:  metadata,
		Category:  "测试",
		CreatedAt: now,
		UpdatedAt: now,
		Score:     0.95,
	}

	if doc.ID != "test-id" {
		t.Fatalf("ID不匹配, 期望: test-id, 实际: %s", doc.ID)
	}
	if doc.Content != "测试文档内容" {
		t.Fatalf("内容不匹配, 期望: 测试文档内容, 实际: %s", doc.Content)
	}
	if len(doc.Embedding) != 3 {
		t.Fatalf("嵌入向量长度不匹配, 期望: 3, 实际: %d", len(doc.Embedding))
	}
	if doc.Category != "测试" {
		t.Fatalf("类别不匹配, 期望: 测试, 实际: %s", doc.Category)
	}
	if doc.Score != 0.95 {
		t.Fatalf("分数不匹配, 期望: 0.95, 实际: %f", doc.Score)
	}
	if doc.Metadata["author"] != "test" {
		t.Fatalf("元数据不匹配")
	}
}

func TestSearchResult_Structure(t *testing.T) {
	duration := 100 * time.Millisecond
	docs := []Document{
		{ID: "1", Content: "文档1", Category: "测试"},
		{ID: "2", Content: "文档2", Category: "测试"},
	}

	result := SearchResult{
		Documents:  docs,
		Query:      "搜索查询",
		TotalCount: 2,
		SearchTime: duration,
	}

	if len(result.Documents) != 2 {
		t.Fatalf("文档数量不匹配, 期望: 2, 实际: %d", len(result.Documents))
	}
	if result.Query != "搜索查询" {
		t.Fatalf("查询不匹配, 期望: 搜索查询, 实际: %s", result.Query)
	}
	if result.TotalCount != 2 {
		t.Fatalf("总数不匹配, 期望: 2, 实际: %d", result.TotalCount)
	}
	if result.SearchTime != duration {
		t.Fatalf("搜索时间不匹配, 期望: %v, 实际: %v", duration, result.SearchTime)
	}
}

func TestConfig_DefaultValues(t *testing.T) {
	config := DefaultConfig

	if config.Host != "localhost" {
		t.Fatalf("默认主机不正确, 期望: localhost, 实际: %s", config.Host)
	}
	if config.Port != 8000 {
		t.Fatalf("默认端口不正确, 期望: 8000, 实际: %d", config.Port)
	}
	if config.CollectionName != "default_collection" {
		t.Fatalf("默认集合名称不正确, 期望: default_collection, 实际: %s", config.CollectionName)
	}
	if config.Tenant != "default_tenant" {
		t.Fatalf("默认租户不正确, 期望: default_tenant, 实际: %s", config.Tenant)
	}
	if config.Database != "default_database" {
		t.Fatalf("默认数据库不正确, 期望: default_database, 实际: %s", config.Database)
	}
	if config.Timeout != 30*time.Second {
		t.Fatalf("默认超时不正确, 期望: 30s, 实际: %v", config.Timeout)
	}
	if config.Options == nil {
		t.Fatal("默认选项不应为nil")
	}
}

func TestErrCollectionNotFound_Error(t *testing.T) {
	err := &ErrCollectionNotFound{
		CollectionName: "test_collection",
	}

	expectedMsg := "collection not found: test_collection"
	if err.Error() != expectedMsg {
		t.Fatalf("错误消息不正确, 期望: %s, 实际: %s", expectedMsg, err.Error())
	}
}

func TestErrInvalidCollectionName_Error(t *testing.T) {
	err := &ErrInvalidCollectionName{
		Name:   "invalid..collection",
		Reason: "contains consecutive dots",
	}

	expectedMsg := "invalid collection name 'invalid..collection': contains consecutive dots"
	if err.Error() != expectedMsg {
		t.Fatalf("错误消息不正确, 期望: %s, 实际: %s", expectedMsg, err.Error())
	}
}

func TestErrEmbedderRequired_Error(t *testing.T) {
	err := &ErrEmbedderRequired{}

	expectedMsg := "GitHub embedder instance is required for chroma operations"
	if err.Error() != expectedMsg {
		t.Fatalf("错误消息不正确, 期望: %s, 实际: %s", expectedMsg, err.Error())
	}
}

func TestConfig_Modification(t *testing.T) {
	// 确保修改Config不会影响DefaultConfig
	config := DefaultConfig
	config.Host = "modified-host"
	config.Port = 9999

	if DefaultConfig.Host == "modified-host" {
		t.Fatal("修改config影响了DefaultConfig")
	}
	if DefaultConfig.Port == 9999 {
		t.Fatal("修改config影响了DefaultConfig")
	}
}

func TestConfig_OptionsInitialization(t *testing.T) {
	config := Config{
		Host:           "test-host",
		Port:           8000,
		CollectionName: "test-collection",
		Tenant:         "test-tenant",
		Database:       "test-database",
		Timeout:        30 * time.Second,
		Options:        nil, // 初始为nil
	}

	// 测试Options为nil时的行为
	if config.Options != nil {
		t.Fatal("Options初始应为nil")
	}

	// 手动初始化Options
	config.Options = make(map[string]interface{})
	config.Options["test"] = "value"

	if config.Options["test"] != "value" {
		t.Fatal("Options设置失败")
	}
}

// TestVectorStoreInterface 确保ChromaClient实现了VectorStore接口
func TestVectorStoreInterface(t *testing.T) {
	var _ VectorStore = (*ChromaClient)(nil)
}

// TestChromaBuilderInterface 确保ChromaConfig实现了ChromaBuilder接口  
func TestChromaBuilderInterface(t *testing.T) {
	var _ ChromaBuilder = (*ChromaConfig)(nil)
}

func TestErrorTypes(t *testing.T) {
	// 测试错误类型是否实现了error接口
	var _ error = (*ErrCollectionNotFound)(nil)
	var _ error = (*ErrInvalidCollectionName)(nil)
	var _ error = (*ErrEmbedderRequired)(nil)
}

func TestConfig_DeepCopy(t *testing.T) {
	original := Config{
		Host:           "original-host",
		Port:           8000,
		CollectionName: "original-collection",
		Options:        map[string]interface{}{"key": "value"},
	}

	// 测试直接赋值是否会共享Options map
	copied := original
	copied.Options["new_key"] = "new_value"

	if original.Options["new_key"] != "new_value" {
		t.Fatal("配置Options应该共享引用")
	}

	// 如果需要深拷贝，需要单独处理Options
	deepCopied := Config{
		Host:           original.Host,
		Port:           original.Port,
		CollectionName: original.CollectionName,
		Options:        make(map[string]interface{}),
	}
	
	for k, v := range original.Options {
		deepCopied.Options[k] = v
	}
	
	deepCopied.Options["deep_key"] = "deep_value"
	
	if original.Options["deep_key"] == "deep_value" {
		t.Fatal("深拷贝失败，原始配置被修改")
	}
}