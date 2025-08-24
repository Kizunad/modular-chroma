package chroma

import (
	"context"
	"time"
)

// VectorStore 向量存储核心接口
// 提供文档存储、搜索、管理功能，依赖 GitHub embedder 模块
type VectorStore interface {
	// 文档操作
	Store(ctx context.Context, docs []Document) error
	Get(ctx context.Context, id string) (*Document, error)
	Update(ctx context.Context, docs []Document) error
	Delete(ctx context.Context, ids []string) error

	// 搜索功能
	Search(ctx context.Context, query string, limit int) (*SearchResult, error)
	SearchWithFilter(ctx context.Context, query string, filters map[string]interface{}, limit int) (*SearchResult, error)

	// 批量操作
	ListByCategory(ctx context.Context, category string, limit int, offset int) ([]Document, error)
	Count(ctx context.Context) (int, error)
	Clear(ctx context.Context) error

	// 集合管理
	CreateCollection(ctx context.Context, name string) error
	DeleteCollection(ctx context.Context, name string) error

	// 数据库和租户管理
	CreateTenant(ctx context.Context, tenant string) error
	CreateDatabase(ctx context.Context, tenant, database string) error
	ListDatabases(ctx context.Context, tenant string) ([]string, error)

	// 系统功能
	Health(ctx context.Context) error
	Close() error
}

// Document 文档结构
type Document struct {
	ID        string                 `json:"id"`
	Content   string                 `json:"content"`
	Embedding []float32              `json:"embedding,omitempty"`
	Metadata  map[string]interface{} `json:"metadata"`
	Category  string                 `json:"category"`
	CreatedAt time.Time              `json:"created_at"`
	UpdatedAt time.Time              `json:"updated_at"`
	Score     float32                `json:"score,omitempty"` // 搜索相似度分数
}

// SearchResult 搜索结果
type SearchResult struct {
	Documents  []Document    `json:"documents"`
	Query      string        `json:"query"`
	TotalCount int           `json:"total_count"`
	SearchTime time.Duration `json:"search_time"`
}

// Config Chroma客户端配置
type Config struct {
	Host           string                 `yaml:"host"`
	Port           int                    `yaml:"port"`
	CollectionName string                 `yaml:"collection_name"`
	CollectionID   string                 `yaml:"collection_id"`
	Tenant         string                 `yaml:"tenant"`
	Database       string                 `yaml:"database"`
	Timeout        time.Duration          `yaml:"timeout"`
	Options        map[string]interface{} `yaml:"options"`
}

// DefaultConfig 默认配置
var DefaultConfig = Config{
	Host:           "localhost",
	Port:           8000,
	CollectionName: "default_collection",
	Tenant:         "default_tenant",
	Database:       "default_database",
	Timeout:        30 * time.Second,
	Options:        make(map[string]interface{}),
}

// ChromaBuilder 构建器接口，支持链式调用配置
type ChromaBuilder interface {
	WithHost(host string) ChromaBuilder
	WithPort(port int) ChromaBuilder
	WithCollection(name string) ChromaBuilder
	WithCollectionID(id string) ChromaBuilder
	WithTenant(tenant string) ChromaBuilder
	WithDatabase(database string) ChromaBuilder
	WithTimeout(timeout time.Duration) ChromaBuilder
	WithOption(key string, value interface{}) ChromaBuilder
	LoadConfig(path string) error
	Build() (VectorStore, error)
}

// ErrCollectionNotFound 集合未找到错误
type ErrCollectionNotFound struct {
	CollectionName string
}

func (e *ErrCollectionNotFound) Error() string {
	return "collection not found: " + e.CollectionName
}

// ErrInvalidCollectionName 无效集合名称错误
type ErrInvalidCollectionName struct {
	Name   string
	Reason string
}

func (e *ErrInvalidCollectionName) Error() string {
	return "invalid collection name '" + e.Name + "': " + e.Reason
}

// ErrEmbedderRequired embedder 必需错误
type ErrEmbedderRequired struct{}

func (e *ErrEmbedderRequired) Error() string {
	return "GitHub embedder instance is required for chroma operations"
}