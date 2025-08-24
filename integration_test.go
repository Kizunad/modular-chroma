package chroma

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"testing"
	"time"
)

// 集成测试需要真实的Chroma服务运行
// 设置环境变量来配置测试：
// CHROMA_HOST=localhost
// CHROMA_PORT=8000
// CHROMA_TENANT=default_tenant
// CHROMA_DATABASE=default_database

func envOr(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func skipIfNoChroma(t *testing.T) {
	if os.Getenv("INTEGRATION_TEST") != "1" {
		t.Skip("跳过集成测试，设置 INTEGRATION_TEST=1 来运行")
	}
}

func createIntegrationClient(t *testing.T) (VectorStore, string) {
	skipIfNoChroma(t)
	
	host := envOr("CHROMA_HOST", "localhost")
	portStr := envOr("CHROMA_PORT", "8000")
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatalf("无效端口: %s", portStr)
	}
	
	tenant := envOr("CHROMA_TENANT", "default_tenant")
	database := envOr("CHROMA_DATABASE", "default_database")
	
	// 使用时间戳确保集合名称唯一
	collectionName := fmt.Sprintf("integration_test_%d", time.Now().UnixNano())
	
	embedder := &mockEmbedder{dim: 384} // 使用较大的维度模拟真实场景
	
	client, err := NewChromaStore(embedder).
		WithHost(host).
		WithPort(port).
		WithTenant(tenant).
		WithDatabase(database).
		WithCollection(collectionName).
		WithTimeout(30 * time.Second).
		Build()
		
	if err != nil {
		t.Skipf("无法连接到Chroma服务: %v", err)
	}
	
	return client, collectionName
}

func TestIntegration_FullWorkflow(t *testing.T) {
	ctx := context.Background()
	client, collectionName := createIntegrationClient(t)
	defer func() {
		// 清理：删除测试集合
		_ = client.DeleteCollection(ctx, collectionName)
		_ = client.Close()
	}()

	t.Log("开始完整工作流集成测试")

	// 1. 健康检查
	t.Run("Health", func(t *testing.T) {
		if err := client.Health(ctx); err != nil {
			t.Fatalf("健康检查失败: %v", err)
		}
		t.Log("✓ 健康检查通过")
	})

	// 2. 初始状态检查
	t.Run("InitialState", func(t *testing.T) {
		count, err := client.Count(ctx)
		if err != nil {
			t.Fatalf("获取初始计数失败: %v", err)
		}
		if count != 0 {
			t.Fatalf("初始计数应为0, 实际: %d", count)
		}
		t.Logf("✓ 初始计数为0")
	})

	// 3. 存储文档
	testDocs := []Document{
		createTestDocument("doc1", "人工智能是未来科技发展的重要方向", "AI", map[string]interface{}{
			"author": "张三",
			"year":   2024,
			"type":   "article",
		}),
		createTestDocument("doc2", "机器学习算法在图像识别中的应用", "ML", map[string]interface{}{
			"author": "李四",
			"year":   2024,
			"type":   "research",
		}),
		createTestDocument("doc3", "深度学习神经网络的优化方法", "DL", map[string]interface{}{
			"author": "王五",
			"year":   2023,
			"type":   "tutorial",
		}),
		createTestDocument("doc4", "自然语言处理的最新进展", "NLP", map[string]interface{}{
			"author": "赵六",
			"year":   2024,
			"type":   "survey",
		}),
	}

	t.Run("Store", func(t *testing.T) {
		err := client.Store(ctx, testDocs)
		if err != nil {
			t.Fatalf("存储文档失败: %v", err)
		}
		t.Logf("✓ 成功存储 %d 个文档", len(testDocs))

		// 验证计数
		count, err := client.Count(ctx)
		if err != nil {
			t.Fatalf("存储后获取计数失败: %v", err)
		}
		if count != len(testDocs) {
			t.Fatalf("存储后计数不匹配, 期望: %d, 实际: %d", len(testDocs), count)
		}
		t.Logf("✓ 计数验证通过: %d", count)
	})

	// 4. 获取文档
	t.Run("Get", func(t *testing.T) {
		doc, err := client.Get(ctx, "doc1")
		if err != nil {
			t.Fatalf("获取文档失败: %v", err)
		}
		
		if doc.ID != "doc1" {
			t.Fatalf("文档ID不匹配")
		}
		if doc.Category != "AI" {
			t.Fatalf("文档类别不匹配")
		}
		if doc.Content != "人工智能是未来科技发展的重要方向" {
			t.Fatalf("文档内容不匹配")
		}
		
		t.Logf("✓ 成功获取文档: %s", doc.ID)
	})

	// 5. 搜索功能
	t.Run("Search", func(t *testing.T) {
		// 基础搜索
		result, err := client.Search(ctx, "人工智能", 3)
		if err != nil {
			t.Fatalf("搜索失败: %v", err)
		}
		
		if len(result.Documents) == 0 {
			t.Fatal("搜索结果为空")
		}
		
		if result.Query != "人工智能" {
			t.Fatalf("查询字符串不匹配")
		}
		
		t.Logf("✓ 搜索返回 %d 个结果", len(result.Documents))
		
		// 验证搜索结果包含相关度分数
		for i, doc := range result.Documents {
			if doc.Score < 0 || doc.Score > 1 {
				t.Fatalf("搜索结果 %d 的分数异常: %f", i, doc.Score)
			}
		}
		t.Log("✓ 相关度分数验证通过")
	})

	// 6. 带过滤器的搜索
	t.Run("SearchWithFilter", func(t *testing.T) {
		// 按类别过滤
		result, err := client.SearchWithFilter(ctx, "学习", map[string]interface{}{
			"category": "ML",
		}, 5)
		if err != nil {
			t.Fatalf("带过滤器搜索失败: %v", err)
		}
		
		// 验证所有结果都是ML类别
		for _, doc := range result.Documents {
			if doc.Category != "ML" {
				t.Fatalf("过滤器失效，返回了其他类别: %s", doc.Category)
			}
		}
		
		t.Logf("✓ 带过滤器搜索返回 %d 个结果", len(result.Documents))
	})

	// 7. 按类别列出文档
	t.Run("ListByCategory", func(t *testing.T) {
		docs, err := client.ListByCategory(ctx, "AI", 10, 0)
		if err != nil {
			t.Fatalf("按类别列出文档失败: %v", err)
		}
		
		if len(docs) == 0 {
			t.Fatal("AI类别应该有文档")
		}
		
		for _, doc := range docs {
			if doc.Category != "AI" {
				t.Fatalf("返回了错误类别的文档: %s", doc.Category)
			}
		}
		
		t.Logf("✓ AI类别有 %d 个文档", len(docs))
	})

	// 8. 更新文档
	t.Run("Update", func(t *testing.T) {
		updatedDoc := createTestDocument("doc1", "人工智能和机器学习是现代科技的核心", "AI", map[string]interface{}{
			"author":  "张三",
			"year":    2024,
			"type":    "article",
			"updated": true,
		})
		
		err := client.Update(ctx, []Document{updatedDoc})
		if err != nil {
			t.Fatalf("更新文档失败: %v", err)
		}
		
		// 验证更新后的内容
		doc, err := client.Get(ctx, "doc1")
		if err != nil {
			t.Fatalf("获取更新后的文档失败: %v", err)
		}
		
		if doc.Content != updatedDoc.Content {
			t.Fatalf("文档内容未更新")
		}
		
		if doc.Metadata["updated"] != true {
			t.Fatalf("文档元数据未更新")
		}
		
		t.Log("✓ 文档更新成功")
	})

	// 9. 删除文档
	t.Run("Delete", func(t *testing.T) {
		err := client.Delete(ctx, []string{"doc2", "doc3"})
		if err != nil {
			t.Fatalf("删除文档失败: %v", err)
		}
		
		// 验证文档已删除
		_, err = client.Get(ctx, "doc2")
		if err == nil {
			t.Fatal("文档应该已被删除")
		}
		
		// 验证计数减少
		count, err := client.Count(ctx)
		if err != nil {
			t.Fatalf("删除后获取计数失败: %v", err)
		}
		
		expected := len(testDocs) - 2 // 删除了2个文档
		if count != expected {
			t.Fatalf("删除后计数不正确, 期望: %d, 实际: %d", expected, count)
		}
		
		t.Logf("✓ 成功删除文档，剩余 %d 个", count)
	})

	// 10. 清空集合
	t.Run("Clear", func(t *testing.T) {
		err := client.Clear(ctx)
		if err != nil {
			t.Fatalf("清空集合失败: %v", err)
		}
		
		// 验证集合已清空
		count, err := client.Count(ctx)
		if err != nil {
			t.Fatalf("清空后获取计数失败: %v", err)
		}
		
		if count != 0 {
			t.Fatalf("清空后计数应为0, 实际: %d", count)
		}
		
		t.Log("✓ 集合清空成功")
	})

	t.Log("✅ 完整工作流集成测试通过")
}

func TestIntegration_LargeDataset(t *testing.T) {
	skipIfNoChroma(t)
	
	ctx := context.Background()
	client, collectionName := createIntegrationClient(t)
	defer func() {
		_ = client.DeleteCollection(ctx, collectionName)
		_ = client.Close()
	}()

	t.Log("开始大数据集测试")

	// 创建大量文档
	const numDocs = 50
	docs := make([]Document, numDocs)
	
	categories := []string{"技术", "科学", "历史", "文学", "艺术"}
	
	for i := 0; i < numDocs; i++ {
		category := categories[i%len(categories)]
		content := fmt.Sprintf("这是第 %d 个测试文档，类别是 %s。内容包含了丰富的信息用于测试向量搜索功能。", i+1, category)
		
		docs[i] = createTestDocument(
			fmt.Sprintf("large_doc_%d", i+1),
			content,
			category,
			map[string]interface{}{
				"index":    i + 1,
				"batch":    i / 10,
				"priority": i%3 + 1,
			},
		)
	}

	// 批量存储
	start := time.Now()
	err := client.Store(ctx, docs)
	if err != nil {
		t.Fatalf("批量存储失败: %v", err)
	}
	storeTime := time.Since(start)
	
	t.Logf("✓ 存储 %d 个文档用时: %v", numDocs, storeTime)

	// 验证计数
	count, err := client.Count(ctx)
	if err != nil {
		t.Fatalf("获取计数失败: %v", err)
	}
	
	if count != numDocs {
		t.Fatalf("计数不匹配, 期望: %d, 实际: %d", numDocs, count)
	}

	// 测试搜索性能
	start = time.Now()
	result, err := client.Search(ctx, "测试文档", 10)
	if err != nil {
		t.Fatalf("搜索失败: %v", err)
	}
	searchTime := time.Since(start)
	
	t.Logf("✓ 搜索用时: %v, 返回 %d 个结果", searchTime, len(result.Documents))

	// 测试不同类别的检索
	for _, category := range categories {
		categoryDocs, err := client.ListByCategory(ctx, category, 20, 0)
		if err != nil {
			t.Fatalf("按类别 %s 列出文档失败: %v", category, err)
		}
		
		expectedCount := numDocs / len(categories)
		if len(categoryDocs) != expectedCount {
			t.Fatalf("类别 %s 的文档数量不正确, 期望: %d, 实际: %d", category, expectedCount, len(categoryDocs))
		}
		
		t.Logf("✓ 类别 %s 有 %d 个文档", category, len(categoryDocs))
	}

	t.Log("✅ 大数据集测试通过")
}

func TestIntegration_ConcurrentOperations(t *testing.T) {
	skipIfNoChroma(t)
	
	ctx := context.Background()
	client, collectionName := createIntegrationClient(t)
	defer func() {
		_ = client.DeleteCollection(ctx, collectionName)
		_ = client.Close()
	}()

	t.Log("开始并发操作测试")

	// 并发存储文档
	const numGoroutines = 5
	const docsPerGoroutine = 10
	
	errChan := make(chan error, numGoroutines)
	
	for g := 0; g < numGoroutines; g++ {
		go func(goroutineID int) {
			docs := make([]Document, docsPerGoroutine)
			for i := 0; i < docsPerGoroutine; i++ {
				docID := fmt.Sprintf("concurrent_doc_%d_%d", goroutineID, i)
				content := fmt.Sprintf("并发测试文档 %d-%d", goroutineID, i)
				docs[i] = createTestDocument(docID, content, "并发测试", map[string]interface{}{
					"goroutine": goroutineID,
					"index":     i,
				})
			}
			
			err := client.Store(ctx, docs)
			errChan <- err
		}(g)
	}

	// 等待所有协程完成
	for i := 0; i < numGoroutines; i++ {
		if err := <-errChan; err != nil {
			t.Fatalf("并发存储失败: %v", err)
		}
	}

	// 验证总计数
	expectedTotal := numGoroutines * docsPerGoroutine
	count, err := client.Count(ctx)
	if err != nil {
		t.Fatalf("获取计数失败: %v", err)
	}
	
	if count != expectedTotal {
		t.Fatalf("并发存储后计数不正确, 期望: %d, 实际: %d", expectedTotal, count)
	}

	t.Logf("✓ 并发存储 %d 个文档成功", expectedTotal)

	// 并发搜索测试
	searchErrChan := make(chan error, numGoroutines)
	
	for g := 0; g < numGoroutines; g++ {
		go func(goroutineID int) {
			query := fmt.Sprintf("并发测试文档 %d", goroutineID)
			result, err := client.Search(ctx, query, 5)
			if err != nil {
				searchErrChan <- err
				return
			}
			
			if len(result.Documents) == 0 {
				searchErrChan <- fmt.Errorf("goroutine %d 搜索结果为空", goroutineID)
				return
			}
			
			searchErrChan <- nil
		}(g)
	}

	// 验证并发搜索结果
	for i := 0; i < numGoroutines; i++ {
		if err := <-searchErrChan; err != nil {
			t.Fatalf("并发搜索失败: %v", err)
		}
	}

	t.Log("✓ 并发搜索测试通过")
	t.Log("✅ 并发操作测试通过")
}