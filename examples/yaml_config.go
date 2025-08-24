package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	chroma "github.com/Kizunad/modular-chroma"
	embedder "github.com/Kizunad/modular-embedder"
)

func main() {
	fmt.Println("=== Chroma YAML配置使用示例 ===")

	// 1. 创建YAML配置文件
	fmt.Println("\n1. 创建配置文件...")
	configContent := `
# Chroma向量数据库配置
host: localhost
port: 8000
collection_name: yaml_config_demo
tenant: demo_tenant
database: demo_database
timeout: 45s

# 自定义选项
options:
  debug: true
  batch_size: 100
  max_retries: 3
`

	configFile := "chroma_config.yaml"
	if err := os.WriteFile(configFile, []byte(configContent), 0644); err != nil {
		log.Fatalf("创建配置文件失败: %v", err)
	}
	defer os.Remove(configFile) // 清理临时文件

	fmt.Printf("✓ 配置文件已创建: %s\n", configFile)

	// 2. 创建embedder实例
	fmt.Println("\n2. 创建embedder实例...")
	embedderConfig := embedder.Config{
		Provider: "ollama",
		BaseURL:  "http://localhost:11434",
		Model:    "nomic-embed-text",
		Timeout:  30 * time.Second,
	}

	emb, err := embedder.NewOllamaEmbedder(embedderConfig)
	if err != nil {
		log.Fatalf("创建embedder失败: %v", err)
	}

	// 3. 从YAML文件加载配置并创建客户端
	fmt.Println("\n3. 从YAML文件加载配置...")
	builder := chroma.NewChromaStore(emb)

	if err := builder.LoadConfig(configFile); err != nil {
		log.Fatalf("加载配置文件失败: %v", err)
	}

	// 可以继续使用链式调用来覆盖配置文件中的值
	client, err := builder.
		WithTimeout(60 * time.Second). // 覆盖配置文件中的timeout
		Build()

	if err != nil {
		log.Fatalf("创建Chroma客户端失败: %v", err)
	}
	defer client.Close()

	fmt.Println("✓ 客户端创建成功，使用YAML配置")

	ctx := context.Background()

	// 4. 验证配置生效
	fmt.Println("\n4. 验证服务连接...")
	if err := client.Health(ctx); err != nil {
		log.Fatalf("健康检查失败: %v", err)
	}
	fmt.Println("✓ 服务连接正常")

	// 5. 演示便捷函数 LoadConfigFromFile
	fmt.Println("\n5. 使用便捷函数加载配置...")
	config, err := chroma.LoadConfigFromFile(configFile)
	if err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}

	fmt.Printf("✓ 配置加载成功:\n")
	fmt.Printf("  主机: %s\n", config.Host)
	fmt.Printf("  端口: %d\n", config.Port)
	fmt.Printf("  集合: %s\n", config.CollectionName)
	fmt.Printf("  租户: %s\n", config.Tenant)
	fmt.Printf("  数据库: %s\n", config.Database)
	fmt.Printf("  超时: %v\n", config.Timeout)

	if debug, ok := config.Options["debug"].(bool); ok {
		fmt.Printf("  调试模式: %v\n", debug)
	}
	if batchSize, ok := config.Options["batch_size"].(int); ok {
		fmt.Printf("  批量大小: %d\n", batchSize)
	}

	// 6. 创建测试文档并验证功能
	fmt.Println("\n6. 创建测试文档...")
	testDocs := []chroma.Document{
		{
			ID:       "yaml_doc1",
			Content:  "这是通过YAML配置创建的第一个文档",
			Category: "配置测试",
			Metadata: map[string]interface{}{
				"config_type": "yaml",
				"example":     "basic",
			},
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
		{
			ID:       "yaml_doc2",
			Content:  "YAML配置让Chroma客户端配置变得简单灵活",
			Category: "配置测试",
			Metadata: map[string]interface{}{
				"config_type": "yaml",
				"example":     "advanced",
			},
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
	}

	// 7. 存储和搜索文档
	fmt.Println("\n7. 存储文档...")
	if err := client.Store(ctx, testDocs); err != nil {
		log.Fatalf("存储文档失败: %v", err)
	}
	fmt.Printf("✓ 存储了 %d 个文档\n", len(testDocs))

	fmt.Println("\n8. 搜索文档...")
	searchResult, err := client.Search(ctx, "YAML配置", 3)
	if err != nil {
		log.Fatalf("搜索失败: %v", err)
	}

	fmt.Printf("✓ 搜索结果 (%d个):\n", len(searchResult.Documents))
	for i, doc := range searchResult.Documents {
		fmt.Printf("  %d. [%s] %s\n", i+1, doc.Category, doc.Content)
	}

	// 9. 清理测试数据
	fmt.Println("\n9. 清理测试数据...")
	if err := client.Delete(ctx, []string{"yaml_doc1", "yaml_doc2"}); err != nil {
		log.Fatalf("清理失败: %v", err)
	}
	fmt.Println("✓ 测试数据清理完成")

	fmt.Println("\n=== YAML配置示例完成 ===")
	fmt.Println("🎉 YAML配置功能演示完毕！")
	fmt.Println("\n📝 提示:")
	fmt.Println("  - 配置文件支持所有Chroma客户端选项")
	fmt.Println("  - 可以通过链式调用覆盖配置文件值")
	fmt.Println("  - 支持自定义选项存储在options字段中")
	fmt.Println("  - 便捷函数LoadConfigFromFile可以独立使用")
	fmt.Println("  - 系统会自动创建配置中指定的租户和数据库")
}
