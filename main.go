package main

import (
	"bytes"
	"compress/gzip"
	"database/sql"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"
	"github.com/spf13/viper"
)

// Config 应用配置结构体
type Config struct {
	Database struct {
		MainPath                string `mapstructure:"main_path"`
		BackupPath              string `mapstructure:"backup_path"`
		ConnectionStringTemplate string `mapstructure:"connection_string_template"`
	} `mapstructure:"database"`
	Paths struct {
		InputDir    string `mapstructure:"input_dir"`
		OutputDir   string `mapstructure:"output_dir"`
		MediaBaseDir string `mapstructure:"media_base_dir"`
	} `mapstructure:"paths"`
	Processing struct {
		BatchSize     int    `mapstructure:"batch_size"`
		DefaultFolder string `mapstructure:"default_folder"`
		DefaultTitle  string `mapstructure:"default_title"`
	} `mapstructure:"processing"`
	Debug struct {
		Enabled        bool  `mapstructure:"enabled"`
		SpecificNoteID int64 `mapstructure:"specific_note_id"`
	} `mapstructure:"debug"`
	Export struct {
		Format             string `mapstructure:"format"`
		IncludeImages      bool   `mapstructure:"include_images"`
		PreserveTimestamps bool   `mapstructure:"preserve_timestamps"`
	} `mapstructure:"export"`
}

// Entry 表示一个笔记条目
type Entry struct {
	Key     int64
	Date    int64
	Folder  string
	Title   string
	Data    []byte
	Images  []ImageInfo
}

// ImageInfo 表示图片信息
type ImageInfo struct {
	ID       int64
	FileName string
	FilePath string
	MimeType string
}

var (
	config *Config
)

// initConfig 初始化配置
func initConfig() {
	// 设置默认值
	viper.SetDefault("database.main_path", "input/NoteStore.sqlite")
	viper.SetDefault("database.backup_path", "input/NoteStore_backup.sqlite")
	viper.SetDefault("database.connection_string_template", "%s?cache=shared&mode=rwc")
	viper.SetDefault("paths.input_dir", "input")
	viper.SetDefault("paths.output_dir", "output")
	viper.SetDefault("paths.media_base_dir", "./media")
	viper.SetDefault("processing.batch_size", 50)
	viper.SetDefault("processing.default_folder", "未分类")
	viper.SetDefault("processing.default_title", "无标题")
	viper.SetDefault("debug.enabled", false)
	viper.SetDefault("debug.specific_note_id", 0)
	viper.SetDefault("export.format", "markdown")
	viper.SetDefault("export.include_images", true)
	viper.SetDefault("export.preserve_timestamps", true)

	// 命令行参数
	configFile := flag.String("config", "config.json", "配置文件路径")
	inputDir := flag.String("input", "", "输入目录（覆盖配置文件）")
	outputDir := flag.String("output", "", "输出目录（覆盖配置文件）")
	mediaDir := flag.String("media", "", "媒体文件目录（覆盖配置文件）")
	batchSize := flag.Int("batch-size", 0, "批次大小（覆盖配置文件）")
	debug := flag.Bool("debug", false, "启用调试模式")
	flag.Parse()

	// 设置配置文件路径
	viper.SetConfigFile(*configFile)

	// 读取配置文件
	if err := viper.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); ok {
			log.Printf("配置文件 %s 未找到，使用默认配置", *configFile)
		} else {
			log.Fatalf("读取配置文件失败: %v", err)
		}
	}

	// 命令行参数覆盖配置文件
	if *inputDir != "" {
		viper.Set("paths.input_dir", *inputDir)
	}
	if *outputDir != "" {
		viper.Set("paths.output_dir", *outputDir)
	}
	if *mediaDir != "" {
		viper.Set("paths.media_base_dir", *mediaDir)
	}
	if *batchSize > 0 {
		viper.Set("processing.batch_size", *batchSize)
	}
	if *debug {
		viper.Set("debug.enabled", true)
	}

	// 解析配置到结构体
	config = &Config{}
	if err := viper.Unmarshal(config); err != nil {
		log.Fatalf("解析配置失败: %v", err)
	}

	log.Printf("配置已加载: 输入目录=%s, 输出目录=%s, 媒体目录=%s",
		config.Paths.InputDir, config.Paths.OutputDir, config.Paths.MediaBaseDir)
}

func main() {
	// 初始化配置
	initConfig()

	log.Println("开始导入 Apple Notes 数据...")

	// 读取笔记数据
	entries, err := readEntries()
	if err != nil {
		log.Fatalf("读取笔记数据失败: %v", err)
	}

	log.Printf("成功读取 %d 条笔记\n", len(entries))

	// 写入笔记到文件
	err = writeEntries(entries)
	if err != nil {
		log.Fatalf("写入笔记文件失败: %v", err)
	}

	log.Println("笔记导入完成!")
}

// readEntries 从 SQLite 数据库读取笔记数据
func readEntries() ([]Entry, error) {
	dbPath := config.Database.MainPath

	// 检查数据库文件是否存在
	if _, err := os.Stat(dbPath); os.IsNotExist(err) {
		return nil, fmt.Errorf("数据库文件不存在: %s", dbPath)
	}

	// 尝试使用备份文件
	backupPath := config.Database.BackupPath
	connectionString := fmt.Sprintf(config.Database.ConnectionStringTemplate, backupPath)
	db, err := sql.Open("sqlite3", connectionString)
	if err != nil {
		return nil, fmt.Errorf("打开数据库失败: %v", err)
	}
	defer db.Close()

	
	// 分批查询笔记数据以避免数据库损坏问题
	log.Println("正在分批查询笔记数据 (Z_ENT = 11)...")

	// 先获取所有笔记ID
	idQuery := "SELECT Z_PK FROM ZICCLOUDSYNCINGOBJECT WHERE Z_ENT = 11 AND ZNOTEDATA > 0 ORDER BY Z_PK;"
	idRows, err := db.Query(idQuery)
	if err != nil {
		return nil, fmt.Errorf("查询笔记ID失败: %v", err)
	}
	defer idRows.Close()

	var noteIDs []int64
	for idRows.Next() {
		var id int64
		idRows.Scan(&id)
		noteIDs = append(noteIDs, id)
	}
	idRows.Close()

	log.Printf("找到 %d 条笔记", len(noteIDs))

	var entries []Entry
	batchSize := config.Processing.BatchSize

	// 分批处理笔记
	for i := 0; i < len(noteIDs); i += batchSize {
		end := i + batchSize
		if end > len(noteIDs) {
			end = len(noteIDs)
		}

		batch := noteIDs[i:end]
		log.Printf("处理批次 %d-%d / %d", i+1, end, len(noteIDs))

		batchEntries, err := processBatch(db, batch)
		if err != nil {
			log.Printf("处理批次 %d-%d 失败: %v", i+1, end, err)
			continue
		}

		entries = append(entries, batchEntries...)
	}

	return entries, nil
}

// processBatch 处理一批笔记
func processBatch(db *sql.DB, noteIDs []int64) ([]Entry, error) {
	var entries []Entry

	var processedCount int
	for _, noteID := range noteIDs {
		entry, err := getNoteEntry(db, noteID)
		if err != nil {
			log.Printf("处理笔记 ID %d 失败: %v", noteID, err)
			continue
		}
		if entry != nil {
			entries = append(entries, *entry)
			processedCount++
		}
	}
	log.Printf("批次处理完成，成功处理 %d/%d 条笔记", processedCount, len(noteIDs))

	return entries, nil
}

// getNoteEntry 获取单个笔记条目
func getNoteEntry(db *sql.DB, noteID int64) (*Entry, error) {
	query := `
		SELECT Z_PK, ZFOLDER, ZNOTEDATA, ZCREATIONDATE1, ZTITLE1
		FROM ZICCLOUDSYNCINGOBJECT
		WHERE Z_PK = ? AND Z_ENT = 11;
	`

	var entry Entry
	var folderID sql.NullInt64
	var noteDataID sql.NullInt64
	var title sql.NullString
	var date sql.NullInt64

	err := db.QueryRow(query, noteID).Scan(&entry.Key, &folderID, &noteDataID, &date, &title)
	if err != nil {
		return nil, err
	}

	// 处理标题
	if title.Valid && title.String != "" {
		entry.Title = title.String
	} else {
		entry.Title = config.Processing.DefaultTitle
	}

	// 处理日期
	if date.Valid && date.Int64 > 0 {
		entry.Date = (date.Int64 + 978307200) * 1000
	} else {
		entry.Date = time.Now().UnixMilli()
	}

	// 设置默认文件夹
	entry.Folder = config.Processing.DefaultFolder

	// 获取笔记数据
	if noteDataID.Valid && noteDataID.Int64 > 0 {
		data, err := getNoteData(db, noteDataID.Int64)
		if err != nil {
			return nil, fmt.Errorf("获取笔记数据失败: %v", err)
		}
		entry.Data = data
	}

	// 获取文件夹名称
	if folderID.Valid && folderID.Int64 > 0 {
		folderName, err := getFolderName(db, folderID.Int64)
		if err == nil {
			entry.Folder = folderName
		}
	}

	// 获取笔记中的图片
	entry.Images, err = getNoteImages(db, entry.Key)

	// 调试：如果启用调试模式，对特定笔记显示图片信息
	if config.Debug.Enabled && entry.Key == config.Debug.SpecificNoteID && len(entry.Images) > 0 {
		log.Printf("笔记 %d 找到 %d 张图片", entry.Key, len(entry.Images))
		for i, img := range entry.Images {
			log.Printf("  图片 %d: %s (%s)", i+1, img.FileName, img.MimeType)
		}
	}

	return &entry, nil
}

// getNoteImages 获取笔记中的所有图片
func getNoteImages(db *sql.DB, noteID int64) ([]ImageInfo, error) {
	var images []ImageInfo

	// 1. 首先查找通过 Media 字段关联的图片
	mediaQuery := `
		SELECT
			f.Z_PK as folder_id,
			f.ZMEDIA as media_id
		FROM ZICCLOUDSYNCINGOBJECT f
		WHERE f.ZNOTE = ? AND f.Z_ENT = 4 AND f.ZMEDIA > 0
		ORDER BY f.Z_PK;
	`

	rows, err := db.Query(mediaQuery, noteID)
	if err != nil {
		log.Printf("查询 Media 关联失败: %v", err)
	} else {
		defer rows.Close()

		var mediaIDs []int64
		for rows.Next() {
			var folderID, mediaID sql.NullInt64
			if err := rows.Scan(&folderID, &mediaID); err != nil {
				continue
			}
			if mediaID.Valid && mediaID.Int64 > 0 {
				mediaIDs = append(mediaIDs, mediaID.Int64)
			}
		}

		// 查找每个 Media 对象的详细信息
		for _, mediaID := range mediaIDs {
			mediaQuery := `
				SELECT
					m.Z_PK,
					m.ZFILENAME,
					m.ZTYPEUTI,
					m.ZIDENTIFIER
				FROM ZICCLOUDSYNCINGOBJECT m
				WHERE m.Z_PK = ? AND m.Z_ENT = 10;
			`

			var pk sql.NullInt64
			var filename, mimeType, identifier sql.NullString

			err := db.QueryRow(mediaQuery, mediaID).Scan(&pk, &filename, &mimeType, &identifier)
			if err != nil {
				log.Printf("查询 Media 对象 %d 失败: %v", mediaID, err)
				continue
			}

			detectedMimeType := mimeType.String
			imgFilename := filename.String

			// 构建图片文件路径
			var imgFilePath string
			if identifier.Valid && identifier.String != "" {
				// 使用 ZIDENTIFIER 构建路径，不添加额外的子目录
				imgFilePath = filepath.Join(
					config.Paths.MediaBaseDir,
					identifier.String,
					imgFilename,
				)
			} else {
				// 如果没有 identifier，使用默认路径
				imgFilePath = filepath.Join(
					config.Paths.MediaBaseDir,
					fmt.Sprintf("%08x", pk.Int64), // 使用ID作为子目录
					imgFilename,
				)
			}

			images = append(images, ImageInfo{
				ID:       pk.Int64,
				FileName: imgFilename,
				FilePath: imgFilePath,
				MimeType: detectedMimeType,
			})
		}
	}

	inlineImages, err := extractInlineImages(db, noteID)
	if err == nil && len(inlineImages) > 0 {
		images = append(images, inlineImages...)
	}

	return images, nil
}

// detectImageType 检测图片类型
func detectImageType(data []byte) string {
	if len(data) < 8 {
		return "application/octet-stream"
	}

	if bytes.HasPrefix(data, []byte{0xFF, 0xD8, 0xFF}) {
		return "image/jpeg"
	} else if bytes.HasPrefix(data, []byte{0x89, 0x50, 0x4E, 0x47}) {
		return "image/png"
	} else if bytes.HasPrefix(data, []byte{0x47, 0x49, 0x46}) {
		return "image/gif"
	} else if bytes.HasPrefix(data, []byte{0x42, 0x4D}) {
		return "image/bmp"
	} else if bytes.HasPrefix(data, []byte{0x52, 0x49, 0x46, 0x46}) && bytes.Contains(data[:12], []byte("WEBP")) {
		return "image/webp"
	}

	return "application/octet-stream"
}

// getFileExtension 根据 MIME 类型获取文件扩展名
func getFileExtension(mimeType string) string {
	switch mimeType {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/gif":
		return ".gif"
	case "image/bmp":
		return ".bmp"
	case "image/webp":
		return ".webp"
	}
	return ""
}

// trimExtension 移除文件名的扩展名
func trimExtension(filename string) string {
	ext := filepath.Ext(filename)
	if ext != "" {
		return filename[:len(filename)-len(ext)]
	}
	return filename
}
	
// extractInlineImages 从笔记数据中提取内联图片
func extractInlineImages(db *sql.DB, noteID int64) ([]ImageInfo, error) {
	var images []ImageInfo

	// 尝试多种方法查找内联图片的实际数据

	// 方法1: 查找与笔记直接相关的图片对象（Z_ENT = 10）
	imageQuery1 := `
		SELECT
			i.Z_PK,
			i.ZFILENAME,
			i.ZTYPEUTI,
			d.ZDATA
		FROM ZICCLOUDSYNCINGOBJECT i
		LEFT JOIN ZICNOTEDATA d ON d.ZNOTE = i.Z_PK
		WHERE i.Z_ENT = 10 AND i.Z_PK IN (
			SELECT Z_PK FROM ZICCLOUDSYNCINGOBJECT
			WHERE ZNOTE = ? AND Z_ENT != 11
		)
		ORDER BY i.Z_PK;
	`

	rows, err := db.Query(imageQuery1, noteID)
	if err == nil {
		defer rows.Close()

		for rows.Next() {
			var pk sql.NullInt64
			var filename, mimeType sql.NullString
			var imageData []byte

			if err := rows.Scan(&pk, &filename, &mimeType, &imageData); err != nil {
				continue
			}

			if pk.Valid && len(imageData) > 0 {
				detectedMimeType := mimeType.String
				imgFilename := filename.String

				images = append(images, ImageInfo{
					ID:       pk.Int64,
					FileName: imgFilename,
					FilePath: "",
					MimeType: detectedMimeType,
				})
			}
		}
	}

	// 方法2: 查找笔记ID作为父对象的所有图片
	imageQuery2 := `
		SELECT
			i.Z_PK,
			i.ZFILENAME,
			i.ZTYPEUTI,
			d.ZDATA
		FROM ZICCLOUDSYNCINGOBJECT i
		LEFT JOIN ZICNOTEDATA d ON d.ZNOTE = i.Z_PK
		WHERE i.Z_ENT = 10 AND i.Z_PK IN (
			SELECT Z_PK FROM ZICCLOUDSYNCINGOBJECT
			WHERE Z_PK != ? AND Z_PK IN (
				SELECT Z_PK FROM ZICCLOUDSYNCINGOBJECT
				WHERE Z_PK = ? OR ZNOTE = ? OR ZMEDIA = ?
			)
		)
		ORDER BY i.Z_PK;
	`

	rows2, err := db.Query(imageQuery2, noteID, noteID, noteID, noteID)
	if err == nil {
		defer rows2.Close()

		for rows2.Next() {
			var pk sql.NullInt64
			var filename, mimeType sql.NullString
			var imageData []byte

			if err := rows2.Scan(&pk, &filename, &mimeType, &imageData); err != nil {
				continue
			}

			if pk.Valid && len(imageData) > 0 {
				detectedMimeType := mimeType.String
				imgFilename := filename.String

				images = append(images, ImageInfo{
					ID:       pk.Int64,
					FileName: imgFilename,
					FilePath: "",
					MimeType: detectedMimeType,
				})
			}
		}
	}

	// 如果找到了实际图片数据，返回它们
	if len(images) > 0 {
		log.Printf("笔记 %d 通过直接查找找到了 %d 张图片", noteID, len(images))
		return images, nil
	}

	// 方法3: 分析笔记内容中的图片标记
	query := "SELECT ZDATA FROM ZICNOTEDATA WHERE ZNOTE = ?"
	var noteData []byte
	err = db.QueryRow(query, noteID).Scan(&noteData)
	if err != nil {
		return nil, fmt.Errorf("获取笔记数据失败: %v", err)
	}

	// 解压数据
	decompressedData, err := decompress(noteData)
	if err != nil {
		return nil, fmt.Errorf("解压数据失败: %v", err)
	}

	// 分析内容中的图片标记
	dataStr := string(decompressedData)
	imageMarkers := []string{"￼", "�"}

	imageCount := 0
	for _, marker := range imageMarkers {
		if strings.Contains(dataStr, marker) {
			count := strings.Count(dataStr, marker)
			imageCount += count
			log.Printf("笔记 %d 发现图片标记 '%s'，共 %d 个", noteID, marker, count)
		}
	}

	// 检查是否包含图片文件扩展名
	if strings.Contains(dataStr, ".png") || strings.Contains(dataStr, ".jpg") || strings.Contains(dataStr, ".jpeg") {
		log.Printf("笔记 %d 数据中包含图片文件扩展名", noteID)
	}

	// 为检测到的图片标记创建占位记录
	for i := 0; i < imageCount; i++ {
		img := ImageInfo{
			ID:       int64(i)*1000 + noteID, // 生成唯一ID
			FileName: fmt.Sprintf("inline_image_%d_%d.png", noteID, i+1),
			FilePath: fmt.Sprintf("[内联图片 %d]", i+1), // 标记这是内联图片
			MimeType: "image/png",
		}
		images = append(images, img)
	}

	if len(images) > 0 {
		log.Printf("笔记 %d 记录了 %d 个内联图片位置", noteID, len(images))
	}

	return images, nil
}


// writeEntries 将笔记写入文件
func writeEntries(entries []Entry) error {
	log.Printf("开始写入 %d 条笔记到文件", len(entries))

	var successCount, errorCount int
	for _, entry := range entries {
		
		// 创建文件夹
		directoryPath := filepath.Join(config.Paths.OutputDir, sanitizePath(entry.Folder))
		if err := os.MkdirAll(directoryPath, 0755); err != nil {
			log.Printf("创建目录失败 %s: %v", directoryPath, err)
			continue
		}

		// 创建图片子文件夹
		imagesPath := filepath.Join(directoryPath, "images")
		if len(entry.Images) > 0 {
			if err := os.MkdirAll(imagesPath, 0755); err != nil {
				log.Printf("创建图片目录失败 %s: %v", imagesPath, err)
				continue
			}
		}

		// 生成文件名
		filename := fmt.Sprintf("%d - %s.md", entry.Key, sanitizeFilename(entry.Title))
		filenameWithPath := filepath.Join(directoryPath, filename)

		// 解压并获取纯文本内容
		decompressedData, err := decompress(entry.Data)
		if err != nil {
			log.Printf("解压笔记数据失败 %s: %v", entry.Title, err)
			continue
		}
		content, err := getPlainText(decompressedData)
		if err != nil {
			log.Printf("解析笔记内容失败 %s: %v", entry.Title, err)
			continue
		}

		// 构建 Markdown 内容
		var markdownBuilder strings.Builder

		// 添加标题
		markdownBuilder.WriteString(fmt.Sprintf("# %s\n\n", entry.Title))

		// 添加元数据
		markdownBuilder.WriteString(fmt.Sprintf("**创建时间**: %s\n\n", time.Unix(entry.Date/1000, 0).Format("2006-01-02 15:04:05")))
		markdownBuilder.WriteString(fmt.Sprintf("**文件夹**: %s\n\n", entry.Folder))

		// 添加笔记内容
		markdownBuilder.WriteString("## 内容\n\n")
		markdownBuilder.WriteString(content)
		markdownBuilder.WriteString("\n\n")

		// 添加图片信息
		if len(entry.Images) > 0 {
			markdownBuilder.WriteString("## 图片\n\n")

			for i, image := range entry.Images {
				if image.FilePath != "" && !strings.HasPrefix(image.FilePath, "[") {
					// 实际图片文件，检查文件是否存在并添加 Markdown 图片引用
					relativePath := strings.ReplaceAll(image.FilePath, " ", "\\ ")
					markdownBuilder.WriteString(fmt.Sprintf("![%s](%s)\n\n", image.FileName, relativePath))
				} else {
					// 内联图片或路径为空，显示简单的占位符
					markdownBuilder.WriteString(fmt.Sprintf("![图片 %d](#)\n\n", i+1))
				}
			}
		}

		// 写入 Markdown 文件
		err = os.WriteFile(filenameWithPath, []byte(markdownBuilder.String()), 0644)
		if err != nil {
			log.Printf("写入文件失败 %s: %v", filenameWithPath, err)
			continue
		}

		// 设置文件修改时间
		err = os.Chtimes(filenameWithPath, time.Now(), time.Unix(entry.Date/1000, 0))
		if err != nil {
			log.Printf("设置文件时间失败 %s: %v", filenameWithPath, err)
		}

		log.Printf("成功导出笔记: %s (包含 %d 张图片)", filenameWithPath, len(entry.Images))
		successCount++
	}

	log.Printf("笔记导出完成: 成功 %d 条，失败 %d 条", successCount, errorCount)
	return nil
}

// decompress 解压 GZIP 数据
func decompress(data []byte) ([]byte, error) {
	reader, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("创建 GZIP 读取器失败: %v", err)
	}
	defer reader.Close()

	var buf bytes.Buffer
	_, err = buf.ReadFrom(reader)
	if err != nil {
		return nil, fmt.Errorf("读取 GZIP 数据失败: %v", err)
	}

	return buf.Bytes(), nil
}

// getPlainText 从二进制数据中提取纯文本内容
func getPlainText(data []byte) (string, error) {
	content := string(data)

	// 查找魔术字符串 08 00 10 00 1a
	magicString := "\x08\x00\x10\x00\x1a"
	startIndex := strings.Index(content, magicString)
	if startIndex == -1 {
		return "", fmt.Errorf("未找到起始魔术字符串")
	}

	// 查找 0x12 后的下一个字节
	startIndex = strings.Index(content[startIndex:], "\x12")
	if startIndex == -1 {
		return "", fmt.Errorf("未找到内容起始标记")
	}
	startIndex += 2 // 跳过 \x12 和长度字节

	// 查找结束魔术字符串
	endMagicString := "\x04\x08\x00\x10\x00\x10\x00\x1a\x04\x08\x00"
	endIndex := strings.Index(content[startIndex:], endMagicString)
	if endIndex == -1 {
		return "", fmt.Errorf("未找到结束魔术字符串")
	}
	endIndex += startIndex

	if endIndex <= startIndex {
		return "", fmt.Errorf("无效的内容范围")
	}

	return strings.TrimSpace(content[startIndex:endIndex]), nil
}

// getNoteData 获取笔记的原始数据
func getNoteData(db *sql.DB, noteDataID int64) ([]byte, error) {
	query := "SELECT ZDATA FROM ZICNOTEDATA WHERE Z_PK = ?"
	var data []byte
	err := db.QueryRow(query, noteDataID).Scan(&data)
	if err != nil {
		return nil, err
	}
	return data, nil
}

// getFolderName 获取文件夹名称
func getFolderName(db *sql.DB, folderID int64) (string, error) {
	query := "SELECT ZTITLE2 FROM ZICCLOUDSYNCINGOBJECT WHERE Z_PK = ? AND Z_ENT = 4"
	var folderName sql.NullString
	err := db.QueryRow(query, folderID).Scan(&folderName)
	if err != nil {
		log.Printf("获取文件夹名称失败 (ID: %d): %v", folderID, err)
		return config.Processing.DefaultFolder, nil // 返回默认文件夹而不是错误
	}

	if folderName.Valid && folderName.String != "" {
		return folderName.String, nil
	}
	return config.Processing.DefaultFolder, nil
}

// sanitizeFilename 清理文件名中的非法字符
func sanitizeFilename(filename string) string {
	// 移除或替换文件名中的非法字符
	illegalChars := []string{"/", "\\", ":", "*", "?", "\"", "<", ">", "|"}
	result := filename
	for _, char := range illegalChars {
		result = strings.ReplaceAll(result, char, "_")
	}
	return result
}

// sanitizePath 清理路径中的非法字符
func sanitizePath(path string) string {
	// 移除或替换路径中的非法字符
	illegalChars := []string{"/", "\\", ":", "*", "?", "\"", "<", ">", "|"}
	result := path
	for _, char := range illegalChars {
		result = strings.ReplaceAll(result, char, "_")
	}
	return result
}