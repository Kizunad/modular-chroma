package chroma

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/Kizunad/modular-embedder"
	"gopkg.in/yaml.v2"
)

// ChromaConfig 配置管理器
type ChromaConfig struct {
	config   Config
	embedder embedder.Embedder // GitHub embedder 实例 (必需)
}

// NewChromaStore 创建新的 Chroma 存储构建器 (需要 GitHub embedder)
func NewChromaStore(emb embedder.Embedder) ChromaBuilder {
	if emb == nil {
		panic("GitHub embedder instance cannot be nil")
	}

	return &ChromaConfig{
		config:   DefaultConfig,
		embedder: emb,
	}
}

// WithHost 设置主机地址
func (c *ChromaConfig) WithHost(host string) ChromaBuilder {
	c.config.Host = host
	return c
}

// WithPort 设置端口
func (c *ChromaConfig) WithPort(port int) ChromaBuilder {
	c.config.Port = port
	return c
}

// WithCollection 设置集合名称
func (c *ChromaConfig) WithCollection(name string) ChromaBuilder {
	c.config.CollectionName = name
	return c
}

// WithCollectionID 设置集合ID
func (c *ChromaConfig) WithCollectionID(id string) ChromaBuilder {
	c.config.CollectionID = id
	return c
}

// WithTenant 设置租户
func (c *ChromaConfig) WithTenant(tenant string) ChromaBuilder {
	c.config.Tenant = tenant
	return c
}

// WithDatabase 设置数据库
func (c *ChromaConfig) WithDatabase(database string) ChromaBuilder {
	c.config.Database = database
	return c
}

// WithTimeout 设置超时时间
func (c *ChromaConfig) WithTimeout(timeout time.Duration) ChromaBuilder {
	c.config.Timeout = timeout
	return c
}

// WithOption 设置自定义选项
func (c *ChromaConfig) WithOption(key string, value interface{}) ChromaBuilder {
	if c.config.Options == nil {
		c.config.Options = make(map[string]interface{})
	}
	c.config.Options[key] = value
	return c
}

// LoadConfig 从YAML文件加载配置
func (c *ChromaConfig) LoadConfig(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("读取配置文件失败: %w", err)
	}

	var fileConfig Config
	if err := yaml.Unmarshal(data, &fileConfig); err != nil {
		return fmt.Errorf("解析配置文件失败: %w", err)
	}

	// 合并配置，文件配置覆盖默认值
	if fileConfig.Host != "" {
		c.config.Host = fileConfig.Host
	}
	if fileConfig.Port != 0 {
		c.config.Port = fileConfig.Port
	}
	if fileConfig.CollectionName != "" {
		c.config.CollectionName = fileConfig.CollectionName
	}
	if fileConfig.CollectionID != "" {
		c.config.CollectionID = fileConfig.CollectionID
	}
	if fileConfig.Tenant != "" {
		c.config.Tenant = fileConfig.Tenant
	}
	if fileConfig.Database != "" {
		c.config.Database = fileConfig.Database
	}
	if fileConfig.Timeout != 0 {
		c.config.Timeout = fileConfig.Timeout
	}
	if fileConfig.Options != nil {
		if c.config.Options == nil {
			c.config.Options = make(map[string]interface{})
		}
		for k, v := range fileConfig.Options {
			c.config.Options[k] = v
		}
	}

	return nil
}

// Build 构建 VectorStore 实例
func (c *ChromaConfig) Build() (VectorStore, error) {
	// 验证 embedder
	if c.embedder == nil {
		return nil, &ErrEmbedderRequired{}
	}

	// 验证集合名称
	if err := validateCollectionName(c.config.CollectionName); err != nil {
		return nil, &ErrInvalidCollectionName{
			Name:   c.config.CollectionName,
			Reason: err.Error(),
		}
	}

	// 设置默认值
	if c.config.Timeout == 0 {
		c.config.Timeout = DefaultConfig.Timeout
	}
	if c.config.Options == nil {
		c.config.Options = make(map[string]interface{})
	}

	return NewChromaClient(c.config, c.embedder)
}

// GetConfig 获取配置 (用于测试)
func (c *ChromaConfig) GetConfig() Config {
	return c.config
}

// GetEmbedder 获取 embedder (用于测试)
func (c *ChromaConfig) GetEmbedder() embedder.Embedder {
	return c.embedder
}

// LoadConfigFromFile 加载配置文件的便捷方法
func LoadConfigFromFile(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取配置文件失败: %w", err)
	}

	var config Config
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("解析配置文件失败: %w", err)
	}

	// 设置默认值
	if config.Host == "" {
		config.Host = DefaultConfig.Host
	}
	if config.Port == 0 {
		config.Port = DefaultConfig.Port
	}
	if config.CollectionName == "" {
		config.CollectionName = DefaultConfig.CollectionName
	}
	if config.Tenant == "" {
		config.Tenant = DefaultConfig.Tenant
	}
	if config.Database == "" {
		config.Database = DefaultConfig.Database
	}
	if config.Timeout == 0 {
		config.Timeout = DefaultConfig.Timeout
	}
	if config.Options == nil {
		config.Options = make(map[string]interface{})
	}

	return &config, nil
}

// validateCollectionName 验证集合名称 (严格按照 AHS 标准)
func validateCollectionName(name string) error {
	if len(name) < 3 || len(name) > 512 {
		return fmt.Errorf("集合名称长度必须在 3-512 字符之间，当前长度 %d", len(name))
	}

	// 仅允许 [a-zA-Z0-9._-]
	for _, char := range name {
		if !((char >= 'a' && char <= 'z') ||
			(char >= 'A' && char <= 'Z') ||
			(char >= '0' && char <= '9') ||
			char == '.' || char == '_' || char == '-') {
			return fmt.Errorf("集合名称包含无效字符 '%c'，仅允许 [a-zA-Z0-9._-]", char)
		}
	}

	// 开头和结尾必须是字母或数字
	firstChar := rune(name[0])
	lastChar := rune(name[len(name)-1])

	if !((firstChar >= 'a' && firstChar <= 'z') ||
		(firstChar >= 'A' && firstChar <= 'Z') ||
		(firstChar >= '0' && firstChar <= '9')) {
		return fmt.Errorf("集合名称必须以字母或数字开头，当前首字符 '%c'", firstChar)
	}

	if !((lastChar >= 'a' && lastChar <= 'z') ||
		(lastChar >= 'A' && lastChar <= 'Z') ||
		(lastChar >= '0' && lastChar <= '9')) {
		return fmt.Errorf("集合名称必须以字母或数字结尾，当前末字符 '%c'", lastChar)
	}

	// 不允许连续的点
	if strings.Contains(name, "..") {
		return fmt.Errorf("集合名称不能包含连续的点")
	}

	return nil
}