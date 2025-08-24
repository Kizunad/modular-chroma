# Modular Chroma

一个现代化的Go语言Chroma向量数据库客户端，基于Chroma v2 API构建，专为模块化架构设计。

## 特性

🚀 **基于Chroma v2 API** - 完整支持最新的Chroma API功能  
🔧 **链式配置** - 流畅的API设计，支持方法链调用  
📁 **YAML配置** - 支持从配置文件加载设置  
🧩 **模块化设计** - 依赖GitHub上的embedder模块，松耦合架构  
🛡️ **自动管理** - 自动创建租户、数据库和集合  
📊 **完整CRUD** - 支持文档的创建、读取、更新、删除操作  
🔍 **向量搜索** - 强大的向量相似性搜索功能  
🏷️ **元数据过滤** - 支持基于元数据的搜索过滤  
✅ **完整测试** - 包含单元测试和集成测试  

## 快速开始

### 安装

```bash
go get github.com/Kizunad/modular-chroma
go get github.com/Kizunad/modular-embedder
```

### 基础使用

```go
package main

import (
    "context"
    "log"
    "time"

    "github.com/Kizunad/modular-chroma"
    "github.com/Kizunad/modular-embedder"
)

func main() {
    // 1. 创建embedder实例
    embedderConfig := embedder.Config{
        Provider: "ollama",
        BaseURL:  "http://localhost:11434",
        Model:    "qwen2.5:7b",
        Timeout:  30 * time.Second,
    }
    
    emb, err := embedder.NewOllamaEmbedder(embedderConfig)
    if err != nil {
        log.Fatal(err)
    }

    // 2. 创建Chroma客户端
    client, err := chroma.NewChromaStore(emb).
        WithHost("localhost").
        WithPort(8000).
        WithCollection("my_documents").
        Build()
        
    if err != nil {
        log.Fatal(err)
    }
    defer client.Close()

    ctx := context.Background()

    // 3. 创建文档
    docs := []chroma.Document{
        {
            ID:       "doc1",
            Content:  "人工智能是计算机科学的一个分支",
            Category: "AI",
            Metadata: map[string]interface{}{
                "author": "张三",
                "year":   2024,
            },
            CreatedAt: time.Now(),
            UpdatedAt: time.Now(),
        },
    }

    // 4. 存储文档
    if err := client.Store(ctx, docs); err != nil {
        log.Fatal(err)
    }

    // 5. 搜索文档
    result, err := client.Search(ctx, "什么是人工智能", 5)
    if err != nil {
        log.Fatal(err)
    }

    for _, doc := range result.Documents {
        fmt.Printf("文档: %s (相似度: %.3f)\n", doc.Content, doc.Score)
    }
}
```

### YAML配置使用

创建配置文件 `chroma_config.yaml`:

```yaml
host: localhost
port: 8000
collection_name: my_collection
tenant: my_tenant
database: my_database
timeout: 30s

options:
  debug: true
  batch_size: 100
```

使用配置文件：

```go
// 从配置文件加载
builder := chroma.NewChromaStore(emb)
if err := builder.LoadConfig("chroma_config.yaml"); err != nil {
    log.Fatal(err)
}

client, err := builder.Build()
if err != nil {
    log.Fatal(err)
}
```

## API 文档

### 核心接口

#### VectorStore接口

```go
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
```

#### 链式配置构建器

```go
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
```

### 数据结构

#### Document 文档结构

```go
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
```

#### SearchResult 搜索结果

```go
type SearchResult struct {
    Documents  []Document    `json:"documents"`
    Query      string        `json:"query"`
    TotalCount int           `json:"total_count"`
    SearchTime time.Duration `json:"search_time"`
}
```

#### Config 配置结构

```go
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
```

## 使用示例

### 1. 基础CRUD操作

```go
// 存储文档
docs := []chroma.Document{{ID: "1", Content: "内容", Category: "类别"}}
err := client.Store(ctx, docs)

// 获取文档
doc, err := client.Get(ctx, "1")

// 更新文档
doc.Content = "新内容"
err = client.Update(ctx, []chroma.Document{*doc})

// 删除文档
err = client.Delete(ctx, []string{"1"})
```

### 2. 搜索操作

```go
// 基础搜索
result, err := client.Search(ctx, "查询文本", 10)

// 带过滤器搜索
filters := map[string]interface{}{
    "category": "AI",
    "year": 2024,
}
result, err := client.SearchWithFilter(ctx, "查询文本", filters, 10)

// 按类别列出
docs, err := client.ListByCategory(ctx, "AI", 10, 0)
```

### 3. 集合管理

```go
// 创建集合
err := client.CreateCollection(ctx, "new_collection")

// 清空集合
err := client.Clear(ctx)

// 删除集合
err := client.DeleteCollection(ctx, "old_collection")

// 获取文档数量
count, err := client.Count(ctx)
```

### 4. 数据库管理

```go
// 创建租户
err := client.CreateTenant(ctx, "new_tenant")

// 创建数据库
err := client.CreateDatabase(ctx, "tenant", "database")

// 列出数据库
databases, err := client.ListDatabases(ctx, "tenant")
```

## 配置选项

### 默认配置

```go
var DefaultConfig = Config{
    Host:           "localhost",
    Port:           8000,
    CollectionName: "default_collection",
    Tenant:         "default_tenant",
    Database:       "default_database",
    Timeout:        30 * time.Second,
    Options:        make(map[string]interface{}),
}
```

### 集合名称验证规则

- 长度：3-512字符
- 字符：仅允许 [a-zA-Z0-9._-]
- 开始和结束：必须是字母或数字
- 限制：不能包含连续的点(..)

## 错误处理

```go
// 集合未找到错误
var notFoundErr *chroma.ErrCollectionNotFound
if errors.As(err, &notFoundErr) {
    fmt.Printf("集合 %s 不存在\n", notFoundErr.CollectionName)
}

// 无效集合名称错误
var invalidNameErr *chroma.ErrInvalidCollectionName
if errors.As(err, &invalidNameErr) {
    fmt.Printf("集合名称 %s 无效: %s\n", invalidNameErr.Name, invalidNameErr.Reason)
}

// embedder必需错误
var embedderErr *chroma.ErrEmbedderRequired
if errors.As(err, &embedderErr) {
    fmt.Println("需要提供embedder实例")
}
```

## 测试

### 运行单元测试

```bash
go test -v -short
```

### 运行集成测试

需要运行Chroma服务:

```bash
# 启动Chroma服务
docker run -p 8000:8000 chromadb/chroma

# 运行集成测试
INTEGRATION_TEST=1 go test -v
```

### 测试覆盖率

```bash
go test -v -coverprofile=coverage.out
go tool cover -html=coverage.out
```

## 依赖

- **[modular-embedder](https://github.com/Kizunad/modular-embedder)** - GitHub上的embedder模块
- **[gopkg.in/yaml.v2](https://gopkg.in/yaml.v2)** - YAML配置文件支持

## 兼容性

- Go 1.21+
- Chroma v2 API
- 支持Linux、macOS、Windows

## 示例项目

在 `examples/` 目录中可以找到完整的使用示例：

- `basic_usage.go` - 基础功能演示
- `yaml_config.go` - YAML配置使用

运行示例：

```bash
# 基础使用示例
go run examples/basic_usage.go

# YAML配置示例
go run examples/yaml_config.go
```

## 许可证

MIT License

## 贡献

欢迎提交Issue和Pull Request！

## 架构设计

本项目采用模块化设计：

1. **核心接口** (`interfaces.go`) - 定义VectorStore接口和数据结构
2. **客户端实现** (`client.go`) - Chroma v2 API客户端实现
3. **集合管理** (`collection.go`) - 集合CRUD和UUID解析
4. **配置管理** (`config.go`) - 链式配置和YAML支持
5. **日志系统** (`logger.go`) - 简化的结构化日志
6. **完整测试** (`*_test.go`) - 单元测试和集成测试

设计原则：
- 🎯 **简单易用** - API直观，5分钟上手
- 🔧 **高度可配置** - 支持链式调用和YAML配置
- 🛡️ **健壮可靠** - 自动错误重试和资源管理
- 📚 **完整文档** - 详细的使用说明和示例代码