# Apple Notes 导出工具

一个用 Go 语言编写的 Apple Notes 数据导出工具，可以将 Apple Notes 的笔记数据导出为 Markdown 格式文件，保持原有文件夹结构和时间戳。

## 功能特性

- 📱 **完整导出**: 从 Apple Notes 数据库中提取所有笔记内容
- 📁 **保持结构**: 保持原有的文件夹组织结构
- 🖼️ **图片支持**: 自动识别和处理笔记中的图片信息
- 📝 **Markdown 格式**: 导出为标准 Markdown 格式，便于后续编辑
- ⏰ **时间戳保持**: 保留笔记的原始创建时间
- 🎛️ **灵活配置**: 支持配置文件和命令行参数
- 📊 **进度反馈**: 实时显示处理进度

## 安装

### 从源码编译

```bash
# 克隆仓库
git clone https://github.com/yourusername/notes-import-go.git
cd notes-import-go

# 下载依赖
go mod download

# 编译
go build -o notes-import main.go
```

### 环境要求

- Go 1.19 或更高版本
- SQLite3 驱动 (自动下载)

## 使用方法

### 1. 准备 Apple Notes 数据库

Apple Notes 的数据库通常位于以下位置：

**macOS:**
```
~/Library/Group Containers/group.com.apple.notes/NoteStore.sqlite
```

**注意**:
- 建议先复制数据库文件到工作目录，避免损坏原始数据
- 如果 Notes 正在运行，请先退出应用以释放数据库锁定

### 2. 基本使用

```bash
# 使用默认配置
./notes-import

# 指定自定义路径
./notes-import -input ./my-notes -output ./export -media ./media-files

# 使用自定义配置文件
./notes-import -config my-config.json
```

### 3. 配置选项

#### 配置文件 (config.json)

```json
{
  "database": {
    "main_path": "input/NoteStore.sqlite",
    "backup_path": "input/NoteStore_backup.sqlite",
    "connection_string_template": "%s?cache=shared&mode=rwc"
  },
  "paths": {
    "input_dir": "input",
    "output_dir": "output",
    "media_base_dir": "./media"
  },
  "processing": {
    "batch_size": 50,
    "default_folder": "未分类",
    "default_title": "无标题"
  },
  "debug": {
    "enabled": false,
    "specific_note_id": 0
  },
  "export": {
    "format": "markdown",
    "include_images": true,
    "preserve_timestamps": true
  }
}
```

#### 命令行参数

```bash
./notes-import [选项]

选项:
  -config string     配置文件路径 (默认 "config.json")
  -input string      输入目录（覆盖配置文件）
  -output string     输出目录（覆盖配置文件）
  -media string      媒体文件目录（覆盖配置文件）
  -batch-size int    批次大小（覆盖配置文件）
  -debug             启用调试模式
```

## 输出结构

导出的文件将按照以下结构组织：

```
output/
├── 文件夹1/
│   ├── 123 - 笔记标题.md
│   ├── 124 - 另一篇笔记.md
│   └── images/
│       ├── image1.jpg
│       └── image2.png
├── 文件夹2/
│   ├── 125 - 第三个笔记.md
│   └── images/
└── 未分类/
    └── 126 - 无标题笔记.md
```

每个 Markdown 文件包含：

- 笔记标题
- 创建时间
- 所属文件夹
- 笔记内容
- 图片引用（如果有）

## 常见问题

### Q: 找不到数据库文件

**A:** 请确认：
1. Apple Notes 已经退出
2. 数据库路径正确
3. 文件权限允许读取

### Q: 导出的图片无法显示

**A:** 检查：
1. `media_base_dir` 配置是否指向正确的媒体文件目录
2. 图片文件是否存在于指定路径
3. 文件权限是否允许读取

### Q: 某些笔记内容为空

**A:** 可能原因：
1. 笔记只包含图片没有文字
2. 笔记数据损坏
3. 权限问题导致无法读取某些数据

### Q: 程序运行缓慢

**A:** 可以：
1. 调整 `batch_size` 参数
2. 使用 SSD 存储数据库文件
3. 关闭其他占用资源的程序

## 开发

### 项目结构

```
notes-import-go/
├── main.go              # 主程序
├── config.json          # 默认配置文件
├── go.mod              # Go 模块文件
├── go.sum              # 依赖校验文件
└── README.md           # 项目说明
```

### 贡献指南

1. Fork 本仓库
2. 创建特性分支 (`git checkout -b feature/AmazingFeature`)
3. 提交更改 (`git commit -m 'Add some AmazingFeature'`)
4. 推送到分支 (`git push origin feature/AmazingFeature`)
5. 打开 Pull Request

### 测试

```bash
# 运行测试
go test ./...

# 运行基准测试
go test -bench=. ./...
```

## 许可证

本项目采用 MIT 许可证 - 查看 [LICENSE](LICENSE) 文件了解详情。

## 免责声明

本工具仅用于个人数据备份和迁移。使用前请：

1. **备份原始数据** - 建议先复制数据库文件
2. **关闭 Notes 应用** - 避免数据冲突
3. **测试小批量** - 先测试少量笔记导出效果

作者不对因使用本工具造成的数据丢失负责。

## 更新日志

### v1.0.0
- 初始版本发布
- 支持基本的笔记导出功能
- 图片信息识别
- 配置文件支持
- 命令行参数支持

## 支持

如果您遇到问题或有建议，请：

1. 查看 [常见问题](#常见问题) 部分
2. 搜索现有的 [Issues](https://github.com/foolgry/notes-import-go/issues)
3. 创建新的 Issue 并提供详细信息

---

**注意**: 本工具为第三方工具，与 Apple Inc. 无关。Apple Notes 是 Apple Inc. 的注册商标。