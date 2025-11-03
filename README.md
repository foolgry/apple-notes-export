# Apple Notes 导出工具 (Go 版本)

这是一个用 Go 语言编写的工具，用于从 Apple Notes 的 SQLite 数据库中提取笔记内容，并将其导出为纯文本文件。

## 功能特性

- ✅ 读取 Apple Notes SQLite 数据库
- ✅ 解压 GZIP 格式的笔记内容
- ✅ 从 Apple 专有格式中提取纯文本
- ✅ 保持原有文件夹结构
- ✅ 保留笔记创建时间
- ✅ 完善的错误处理和日志记录
- ✅ 跨平台支持

## 环境要求

- Go 1.21 或更高版本
- Apple Notes 数据库文件 (`NoteStore.sqlite`)

## 安装和使用

### 1. 克隆或下载项目

```bash
git clone <repository-url>
cd notes-import-go
```

### 2. 安装依赖

```bash
go mod tidy
```

### 3. 准备数据库文件

将 Apple Notes 的数据库文件 `NoteStore.sqlite` 放到 `input/` 目录下：

```bash
mkdir -p input
# 将 NoteStore.sqlite 复制到 input/ 目录
cp /path/to/NoteStore.sqlite input/
```

### 4. 运行程序

```bash
go run main.go
```

或者编译后运行：

```bash
go build -o notes-import
./notes-import
```

### 5. 查看结果

笔记将被导出到 `output/` 目录，按照原有文件夹结构组织。

## 输出格式

- **目录结构**: `output/原文件夹名/`
- **文件命名**: `{ID} - {标题}.txt`
- **文件时间**: 保持笔记的创建时间
- **编码**: UTF-8

## 项目结构

```
notes-import-go/
├── main.go          # 主程序文件
├── go.mod           # Go 模块文件
├── go.sum           # 依赖校验文件
├── input/           # 输入目录（存放 NoteStore.sqlite）
├── output/          # 输出目录（导出的笔记文件）
└── README.md        # 项目说明
```

## 技术实现

### 数据库查询

程序使用以下 SQL 查询从 Apple Notes 数据库中提取数据：

```sql
SELECT
    Z.Z_PK as key,
    _FOLDER.ZTITLE2 as folder,
    NOTEDATA.ZDATA as data,
    Z.ZCREATIONDATE1 as date,
    Z.ZTITLE1 as title
FROM ZICCLOUDSYNCINGOBJECT as Z
INNER JOIN ZICCLOUDSYNCINGOBJECT AS _FOLDER ON Z.ZFOLDER = _FOLDER.Z_PK
INNER JOIN ZICNOTEDATA as NOTEDATA ON Z.ZNOTEDATA = NOTEDATA.Z_PK
WHERE Z.Z_ENT = 8;
```

### 数据处理流程

1. **连接数据库**: 使用 `mattn/go-sqlite3` 驱动连接 SQLite 数据库
2. **查询数据**: 执行 SQL 查询获取笔记元数据和压缩内容
3. **日期转换**: 将 Core Date 格式转换为 Unix 时间戳
4. **解压缩**: 使用标准库 `compress/gzip` 解压数据
5. **内容解析**: 通过特定的字节序列定位实际文本内容
6. **文件输出**: 按文件夹结构创建文本文件并设置时间戳

### 错误处理

- 数据库连接失败检查
- 文件系统操作异常处理
- 数据解析错误捕获
- 详细的日志输出

## 注意事项

1. **数据库文件**: 需要从 macOS 系统中获取 `NoteStore.sqlite` 文件
2. **权限**: 确保程序有读写输入输出目录的权限
3. **备份**: 建议在操作前备份原始数据库文件
4. **编码**: 所有输出文件使用 UTF-8 编码

## 获取 NoteStore.sqlite 文件

在 macOS 上，Apple Notes 的数据库通常位于：

```
~/Library/Group Containers/group.com.apple.notes/NoteStore.sqlite
```

**注意**: 访问此文件可能需要管理员权限，并且建议先备份原始文件。

## 与原版对比

| 特性 | Groovy 原版 | Go 版本 |
|------|-------------|---------|
| 性能 | 中等 | 更高 |
| 跨平台 | 需要 Java 环境 | 单一二进制文件 |
| 依赖 | Gradle, SQLite JDBC | 仅 SQLite 驱动 |
| 错误处理 | 基础 | 更完善 |
| 日志记录 | Logback | 标准库 log |
| 部署 | 需要 JRE | 单文件部署 |

## 许可证

MIT License

## 贡献

欢迎提交 Issue 和 Pull Request！