package chroma

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

// mockEmbedderForConfig 配置测试用的模拟嵌入器
type mockEmbedderForConfig struct{}

func (m *mockEmbedderForConfig) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	return nil, nil
}

func (m *mockEmbedderForConfig) EmbedSingle(ctx context.Context, text string) ([]float32, error) {
	return nil, nil
}

func (m *mockEmbedderForConfig) BatchEmbed(ctx context.Context, texts []string, batchSize int) ([][]float32, error) {
	return nil, nil
}

func (m *mockEmbedderForConfig) GetDimension() int {
	return 768
}

func (m *mockEmbedderForConfig) GetModel() string {
	return "mock-config-embedder"
}

func (m *mockEmbedderForConfig) Health(ctx context.Context) error {
	return nil
}

func TestNewChromaStore(t *testing.T) {
	embedder := &mockEmbedderForConfig{}
	
	builder := NewChromaStore(embedder)
	if builder == nil {
		t.Fatal("NewChromaStore 返回空值")
	}

	config := builder.(*ChromaConfig)
	if config.embedder == nil {
		t.Fatal("embedder 未正确设置")
	}

	// 验证默认配置
	if config.config.Host != DefaultConfig.Host {
		t.Fatalf("默认主机不正确, 期望: %s, 实际: %s", DefaultConfig.Host, config.config.Host)
	}
}

func TestNewChromaStore_NilEmbedder(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("期望panic但没有发生")
		}
	}()
	
	NewChromaStore(nil)
}

func TestChromaConfig_WithHost(t *testing.T) {
	embedder := &mockEmbedderForConfig{}
	builder := NewChromaStore(embedder)
	
	newBuilder := builder.WithHost("custom-host")
	if newBuilder != builder {
		t.Fatal("WithHost 应返回同一个实例")
	}

	config := builder.(*ChromaConfig)
	if config.config.Host != "custom-host" {
		t.Fatalf("主机设置不正确, 期望: custom-host, 实际: %s", config.config.Host)
	}
}

func TestChromaConfig_WithPort(t *testing.T) {
	embedder := &mockEmbedderForConfig{}
	builder := NewChromaStore(embedder).WithPort(9000)
	
	config := builder.(*ChromaConfig)
	if config.config.Port != 9000 {
		t.Fatalf("端口设置不正确, 期望: 9000, 实际: %d", config.config.Port)
	}
}

func TestChromaConfig_WithCollection(t *testing.T) {
	embedder := &mockEmbedderForConfig{}
	builder := NewChromaStore(embedder).WithCollection("test_collection")
	
	config := builder.(*ChromaConfig)
	if config.config.CollectionName != "test_collection" {
		t.Fatalf("集合名称设置不正确, 期望: test_collection, 实际: %s", config.config.CollectionName)
	}
}

func TestChromaConfig_WithCollectionID(t *testing.T) {
	embedder := &mockEmbedderForConfig{}
	builder := NewChromaStore(embedder).WithCollectionID("col123")
	
	config := builder.(*ChromaConfig)
	if config.config.CollectionID != "col123" {
		t.Fatalf("集合ID设置不正确, 期望: col123, 实际: %s", config.config.CollectionID)
	}
}

func TestChromaConfig_WithTenant(t *testing.T) {
	embedder := &mockEmbedderForConfig{}
	builder := NewChromaStore(embedder).WithTenant("test_tenant")
	
	config := builder.(*ChromaConfig)
	if config.config.Tenant != "test_tenant" {
		t.Fatalf("租户设置不正确, 期望: test_tenant, 实际: %s", config.config.Tenant)
	}
}

func TestChromaConfig_WithDatabase(t *testing.T) {
	embedder := &mockEmbedderForConfig{}
	builder := NewChromaStore(embedder).WithDatabase("test_db")
	
	config := builder.(*ChromaConfig)
	if config.config.Database != "test_db" {
		t.Fatalf("数据库设置不正确, 期望: test_db, 实际: %s", config.config.Database)
	}
}

func TestChromaConfig_WithTimeout(t *testing.T) {
	embedder := &mockEmbedderForConfig{}
	timeout := 45 * time.Second
	builder := NewChromaStore(embedder).WithTimeout(timeout)
	
	config := builder.(*ChromaConfig)
	if config.config.Timeout != timeout {
		t.Fatalf("超时设置不正确, 期望: %v, 实际: %v", timeout, config.config.Timeout)
	}
}

func TestChromaConfig_WithOption(t *testing.T) {
	embedder := &mockEmbedderForConfig{}
	builder := NewChromaStore(embedder).WithOption("custom_key", "custom_value")
	
	config := builder.(*ChromaConfig)
	if config.config.Options["custom_key"] != "custom_value" {
		t.Fatalf("自定义选项设置不正确")
	}
}

func TestChromaConfig_LoadConfig(t *testing.T) {
	// 创建临时配置文件
	configContent := `
host: test-host
port: 8080
collection_name: yaml_collection
tenant: yaml_tenant
database: yaml_database
timeout: 60s
options:
  debug: true
  batch_size: 100
`
	
	tmpFile, err := os.CreateTemp("", "chroma_config_*.yaml")
	if err != nil {
		t.Fatalf("创建临时文件失败: %v", err)
	}
	defer os.Remove(tmpFile.Name())
	
	if _, err := tmpFile.WriteString(configContent); err != nil {
		t.Fatalf("写入配置文件失败: %v", err)
	}
	tmpFile.Close()

	embedder := &mockEmbedderForConfig{}
	builder := NewChromaStore(embedder)
	
	err = builder.LoadConfig(tmpFile.Name())
	if err != nil {
		t.Fatalf("加载配置失败: %v", err)
	}

	config := builder.(*ChromaConfig)
	if config.config.Host != "test-host" {
		t.Fatalf("YAML配置主机不正确, 期望: test-host, 实际: %s", config.config.Host)
	}
	if config.config.Port != 8080 {
		t.Fatalf("YAML配置端口不正确, 期望: 8080, 实际: %d", config.config.Port)
	}
	if config.config.CollectionName != "yaml_collection" {
		t.Fatalf("YAML配置集合名称不正确, 期望: yaml_collection, 实际: %s", config.config.CollectionName)
	}
}

func TestChromaConfig_LoadConfig_FileNotFound(t *testing.T) {
	embedder := &mockEmbedderForConfig{}
	builder := NewChromaStore(embedder)
	
	err := builder.LoadConfig("nonexistent_file.yaml")
	if err == nil {
		t.Fatal("期望加载不存在的文件时出错")
	}
	
	if !strings.Contains(err.Error(), "读取配置文件失败") {
		t.Fatalf("错误信息不正确: %v", err)
	}
}

func TestChromaConfig_Build(t *testing.T) {
	embedder := &mockEmbedderForConfig{}
	
	// 由于Build()会尝试连接真实的Chroma服务，这里主要测试配置验证
	builder := NewChromaStore(embedder).
		WithHost("localhost").
		WithPort(8000).
		WithCollection("valid_collection_123")
	
	_, err := builder.Build()
	// 这里会因为无法连接到Chroma服务而失败，但错误应该是连接错误，不是配置错误
	if err != nil && !strings.Contains(err.Error(), "连接失败") {
		// 如果是其他错误（如配置验证错误），则测试失败
		if strings.Contains(err.Error(), "集合名称") || strings.Contains(err.Error(), "embedder") {
			t.Fatalf("配置验证失败: %v", err)
		}
	}
}

func TestChromaConfig_Build_InvalidCollection(t *testing.T) {
	embedder := &mockEmbedderForConfig{}
	
	// 测试无效的集合名称
	builder := NewChromaStore(embedder).WithCollection("invalid..collection")
	
	_, err := builder.Build()
	if err == nil {
		t.Fatal("期望因无效集合名称而构建失败")
	}
	
	var invalidNameErr *ErrInvalidCollectionName
	if !strings.Contains(err.Error(), "invalid collection name") {
		t.Fatalf("期望ErrInvalidCollectionName错误, 实际: %v", err)
	}
	_ = invalidNameErr
}

func TestChromaConfig_Build_NoEmbedder(t *testing.T) {
	config := &ChromaConfig{
		config:   DefaultConfig,
		embedder: nil,
	}
	
	_, err := config.Build()
	if err == nil {
		t.Fatal("期望因缺少embedder而构建失败")
	}
	
	var embedderErr *ErrEmbedderRequired
	if !strings.Contains(err.Error(), "embedder") {
		t.Fatalf("期望ErrEmbedderRequired错误, 实际: %v", err)
	}
	_ = embedderErr
}

func TestLoadConfigFromFile(t *testing.T) {
	// 创建临时配置文件
	configContent := `
host: file-host
port: 9000
collection_name: file_collection
`
	
	tmpFile, err := os.CreateTemp("", "load_config_*.yaml")
	if err != nil {
		t.Fatalf("创建临时文件失败: %v", err)
	}
	defer os.Remove(tmpFile.Name())
	
	if _, err := tmpFile.WriteString(configContent); err != nil {
		t.Fatalf("写入配置文件失败: %v", err)
	}
	tmpFile.Close()

	config, err := LoadConfigFromFile(tmpFile.Name())
	if err != nil {
		t.Fatalf("加载配置文件失败: %v", err)
	}

	if config.Host != "file-host" {
		t.Fatalf("配置主机不正确, 期望: file-host, 实际: %s", config.Host)
	}
	if config.Port != 9000 {
		t.Fatalf("配置端口不正确, 期望: 9000, 实际: %d", config.Port)
	}
}

func TestValidateCollectionName(t *testing.T) {
	testCases := []struct {
		name        string
		collectionName string
		expectError bool
		errorMsg    string
	}{
		{"valid_name", "valid_collection_123", false, ""},
		{"valid_with_dots", "collection.v1.test", false, ""},
		{"valid_with_hyphens", "my-collection-name", false, ""},
		{"too_short", "ab", true, "长度必须在 3-512 字符之间"},
		{"empty", "", true, "长度必须在 3-512 字符之间"},
		{"invalid_chars", "collection@name", true, "包含无效字符"},
		{"start_with_dot", ".collection", true, "必须以字母或数字开头"},
		{"end_with_dot", "collection.", true, "必须以字母或数字结尾"},
		{"consecutive_dots", "collection..name", true, "不能包含连续的点"},
		{"start_with_hyphen", "-collection", true, "必须以字母或数字开头"},
		{"valid_minimum", "abc", false, ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateCollectionName(tc.collectionName)
			
			if tc.expectError {
				if err == nil {
					t.Fatalf("期望错误但没有发生, 集合名称: %s", tc.collectionName)
				}
				if !strings.Contains(err.Error(), tc.errorMsg) {
					t.Fatalf("错误信息不匹配, 期望包含: %s, 实际: %v", tc.errorMsg, err)
				}
			} else {
				if err != nil {
					t.Fatalf("不期望错误但发生了: %v, 集合名称: %s", err, tc.collectionName)
				}
			}
		})
	}
}