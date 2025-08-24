package main

import (
	"context"
	"fmt"
	"log"
	"time"

	chroma "github.com/Kizunad/modular-chroma"
	embedder "github.com/Kizunad/modular-embedder"
)

func main() {
	// 创建embedder实例 - 依赖GitHub模块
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

	// 创建Chroma客户端 - 链式配置
	// 使用默认租户和数据库，系统会自动创建
	client, err := chroma.NewChromaStore(emb).
		WithHost("localhost").
		WithPort(8000).
		WithCollection("my_documents").
		WithTimeout(30 * time.Second).
		Build()

	if err != nil {
		log.Fatalf("创建Chroma客户端失败: %v", err)
	}
	defer client.Close()

	ctx := context.Background()

	fmt.Println("=== Chroma向量数据库基础使用示例 ===")

	// 1. 健康检查
	fmt.Println("\n1. 执行健康检查...")
	if err := client.Health(ctx); err != nil {
		log.Fatalf("健康检查失败: %v", err)
	}
	fmt.Println("✓ 服务健康")

	// 2. 创建文档
	fmt.Println("\n2. 准备文档数据...")
	documents := []chroma.Document{
		{
			ID:       "doc1",
			Content:  "人工智能是计算机科学的一个分支，致力于创建能够执行通常需要人类智能的任务的系统。",
			Category: "AI",
			Metadata: map[string]interface{}{
				"author": "研究员A",
				"topic":  "人工智能基础",
				"level":  "入门",
			},
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
		{
			ID:       "doc2",
			Content:  "机器学习是人工智能的一个子领域，使计算机系统能够从数据中自动学习和改进。",
			Category: "ML",
			Metadata: map[string]interface{}{
				"author": "研究员B",
				"topic":  "机器学习",
				"level":  "中级",
			},
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
		{
			ID:       "doc3",
			Content:  "深度学习使用多层神经网络来学习数据的复杂模式和表示。",
			Category: "DL",
			Metadata: map[string]interface{}{
				"author": "研究员C",
				"topic":  "深度学习",
				"level":  "高级",
			},
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
	}

	// 3. 存储文档
	fmt.Println("\n3. 存储文档到Chroma...")
	if err := client.Store(ctx, documents); err != nil {
		log.Fatalf("存储文档失败: %v", err)
	}
	fmt.Printf("✓ 成功存储 %d 个文档\n", len(documents))

	// 4. 检查文档计数
	fmt.Println("\n4. 检查文档计数...")
	count, err := client.Count(ctx)
	if err != nil {
		log.Fatalf("获取计数失败: %v", err)
	}
	fmt.Printf("✓ 数据库中共有 %d 个文档\n", count)

	// 5. 获取单个文档
	fmt.Println("\n5. 获取单个文档...")
	doc, err := client.Get(ctx, "doc1")
	if err != nil {
		log.Fatalf("获取文档失败: %v", err)
	}
	fmt.Printf("✓ 获取文档: ID=%s, Category=%s\n", doc.ID, doc.Category)
	fmt.Printf("  内容: %s\n", doc.Content)

	// 6. 向量搜索
	fmt.Println("\n6. 执行向量搜索...")
	searchResult, err := client.Search(ctx, "什么是人工智能", 2)
	if err != nil {
		log.Fatalf("搜索失败: %v", err)
	}

	fmt.Printf("✓ 搜索 '%s' 返回 %d 个结果:\n", searchResult.Query, len(searchResult.Documents))
	for i, doc := range searchResult.Documents {
		fmt.Printf("  %d. [%s] %s (相似度: %.3f)\n",
			i+1, doc.Category, doc.Content, doc.Score)
	}
	fmt.Printf("  搜索耗时: %v\n", searchResult.SearchTime)

	// 7. 带过滤器的搜索
	fmt.Println("\n7. 执行带过滤器的搜索...")
	filteredResult, err := client.SearchWithFilter(ctx, "学习", map[string]interface{}{
		"category": "ML",
	}, 3)
	if err != nil {
		log.Fatalf("过滤搜索失败: %v", err)
	}

	fmt.Printf("✓ 在ML类别中搜索 '学习' 返回 %d 个结果:\n", len(filteredResult.Documents))
	for i, doc := range filteredResult.Documents {
		fmt.Printf("  %d. [%s] %s\n", i+1, doc.Category, doc.Content)
	}

	// 8. 按类别列出文档
	fmt.Println("\n8. 按类别列出文档...")
	aiDocs, err := client.ListByCategory(ctx, "AI", 10, 0)
	if err != nil {
		log.Fatalf("按类别列出失败: %v", err)
	}

	fmt.Printf("✓ AI类别有 %d 个文档:\n", len(aiDocs))
	for i, doc := range aiDocs {
		fmt.Printf("  %d. %s\n", i+1, doc.Content)
	}

	// 9. 更新文档
	fmt.Println("\n9. 更新文档...")
	updatedDoc := chroma.Document{
		ID:       "doc1",
		Content:  "人工智能(AI)是计算机科学的前沿分支，专注于创建智能系统来模拟人类认知能力。",
		Category: "AI",
		Metadata: map[string]interface{}{
			"author":  "研究员A",
			"topic":   "人工智能基础",
			"level":   "入门",
			"updated": true,
		},
		UpdatedAt: time.Now(),
	}

	if err := client.Update(ctx, []chroma.Document{updatedDoc}); err != nil {
		log.Fatalf("更新文档失败: %v", err)
	}
	fmt.Println("✓ 文档更新成功")

	// 验证更新
	updatedDocCheck, err := client.Get(ctx, "doc1")
	if err != nil {
		log.Fatalf("获取更新后文档失败: %v", err)
	}
	fmt.Printf("  更新后内容: %s\n", updatedDocCheck.Content)

	// 10. 删除文档
	fmt.Println("\n10. 删除文档...")
	if err := client.Delete(ctx, []string{"doc3"}); err != nil {
		log.Fatalf("删除文档失败: %v", err)
	}
	fmt.Println("✓ 文档删除成功")

	// 验证删除
	finalCount, err := client.Count(ctx)
	if err != nil {
		log.Fatalf("获取最终计数失败: %v", err)
	}
	fmt.Printf("  删除后剩余 %d 个文档\n", finalCount)

	// 11. 演示数据库管理功能
	fmt.Println("\n11. 演示数据库管理...")

	// 列出当前租户下的数据库
	databases, err := client.ListDatabases(ctx, "default_tenant")
	if err != nil {
		log.Printf("列出数据库失败: %v", err)
	} else {
		fmt.Printf("✓ 当前租户有 %d 个数据库: %v\n", len(databases), databases)
	}

	// 创建新的租户和数据库
	newTenant := "demo_tenant"
	newDatabase := "demo_database"

	if err := client.CreateTenant(ctx, newTenant); err != nil {
		log.Printf("创建租户失败: %v", err)
	} else {
		fmt.Printf("✓ 租户 '%s' 创建成功\n", newTenant)
	}

	if err := client.CreateDatabase(ctx, newTenant, newDatabase); err != nil {
		log.Printf("创建数据库失败: %v", err)
	} else {
		fmt.Printf("✓ 数据库 '%s/%s' 创建成功\n", newTenant, newDatabase)
	}

	fmt.Println("\n=== 示例完成 ===")
	fmt.Println("Chroma向量数据库基本操作演示完毕！")
	fmt.Println("\n💡 提示:")
	fmt.Println("  - 系统会自动创建不存在的租户和数据库")
	fmt.Println("  - 使用默认配置可以快速开始")
	fmt.Println("  - 支持向量搜索和元数据过滤")
	fmt.Println("  - 提供完整的CRUD操作")
}
