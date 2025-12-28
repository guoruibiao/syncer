package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/sevlyar/go-daemon"
)

// 服务端配置
var (
	// 通用参数
	runMode = flag.String("mode", "server", "运行模式: server 或 client")

	// 服务端参数
	port      = flag.String("port", "8080", "服务端监听端口")
	daemonize = flag.Bool("daemon", false, "是否以守护进程模式运行")
	logFile   = flag.String("log", "./syncer.log", "日志文件路径")

	// 客户端参数
	serverURL  = flag.String("server", "http://localhost:8080", "服务器URL")
	localDir   = flag.String("monitor_dir", ".", "本地监听根目录")
	targetDir  = flag.String("dest_dir", ".", "服务器目标根目录")
	ignoreDirs = flag.String("ignore", ".git,sync_root", "要忽略的目录列表，用逗号分隔")
	logLevel   = flag.String("loglevel", "info", "日志级别: debug, info")
	interval   = flag.Int("interval", 10, "文件监控间隔时间（秒）")
	verbose    = flag.Bool("verbose", false, "是否启用详细日志")
)

// 全局变量：忽略目录列表
var ignoreDirList []string

// printLogo 打印ASCII logo
func printLogo() {
	// 根据运行模式输出不同的logo
	if *runMode == "server" {
		// syncer-server logo
		fmt.Println(`  _______  _______  _______  _______  _______  _______  _______ `)
		fmt.Println(` |       ||       ||       ||       ||       ||       ||       |`)
		fmt.Println(` |  _____||_     _||  _____||_     _||    ___||    ___||  _____|`)
		fmt.Println(` | |_____   |   |  | |_____   |   |  |   |___ |   |___ | |_____ `)
		fmt.Println(` |_____  |  |   |  |_____  |  |   |  |    ___||    ___||_____  |`)
		fmt.Println(`  _____| |  |   |   _____| |  |   |  |   |___ |   |___  _____| |`)
		fmt.Println(` |_______|  |___|  |_______|  |___|  |_______||_______||_______|`)
		fmt.Println(`                                                                 `)
		fmt.Println(`                       SYNCER-SERVER                               `)
		fmt.Println(`                     File Sync Server                              `)
		fmt.Println(`                          author: tiger                           `)
		fmt.Println("")
	} else {
		// syncer-client logo
		fmt.Println(`  _______  _______  _______  _______  _______  _______  _______ `)
		fmt.Println(` |       ||       ||       ||       ||       ||       ||       |`)
		fmt.Println(` |  _____||_     _||  _____||_     _||    ___||    ___||  _____|`)
		fmt.Println(` | |_____   |   |  | |_____   |   |  |   |___ |   |___ | |_____ `)
		fmt.Println(` |_____  |  |   |  |_____  |  |   |  |    ___||    ___||_____  |`)
		fmt.Println(`  _____| |  |   |   _____| |  |   |  |   |___ |   |___  _____| |`)
		fmt.Println(` |_______|  |___|  |_______|  |___|  |_______||_______||_______|`)
		fmt.Println(`                                                                 `)
		fmt.Println(`                       SYNCER-CLIENT                               `)
		fmt.Println(`                     File Sync Client                              `)
		fmt.Println(`                          author: tiger                           `)
		fmt.Println("")
	}
}

func main() {
	flag.Parse()

	// 解析忽略目录列表
	if *ignoreDirs != "" {
		ignoreDirList = strings.Split(*ignoreDirs, ",")
	}

	// 打印ASCII logo
	printLogo()

	// 设置日志，同时输出到文件和控制台
	log.SetFlags(log.Ldate | log.Ltime | log.Lmicroseconds | log.Llongfile)

	// 创建日志文件
	f, err := os.OpenFile(*logFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		log.Printf("无法打开日志文件，使用标准输出: %v", err)
	} else {
		defer f.Close()
		// 同时输出到文件和控制台
		log.SetOutput(io.MultiWriter(os.Stdout, f))
	}

	// 根据模式选择运行
	switch *runMode {
	case "server":
		runServer()
	case "client":
		runClient()
	default:
		log.Fatalf("无效的运行模式: %s，只能是 server 或 client", *runMode)
	}
}

// 服务端入口
func runServer() {
	log.Printf("服务端启动，监听端口: %s，日志文件: %s", *port, *logFile)

	// 处理守护进程模式
	if *daemonize {
		cxt := &daemon.Context{
			WorkDir: ".",
			Args:    os.Args,
		}

		d, err := cxt.Reborn()
		if err != nil {
			log.Fatalf("无法创建守护进程: %v", err)
		}
		if d != nil {
			// 父进程退出
			log.Printf("守护进程已启动，PID: %d", d.Pid)
			return
		}
		defer cxt.Release()

		log.Printf("守护进程启动成功，PID: %d", os.Getpid())
	}

	// 设置HTTP路由
	http.HandleFunc("/upload", handleUpload)
	http.HandleFunc("/ping", handlePing)

	// 启动HTTP服务器
	server := &http.Server{
		Addr:         ":" + *port,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
	}

	// 处理优雅退出
	go func() {
		quit := make(chan os.Signal, 1)
		signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
		<-quit
		log.Println("接收到退出信号，正在关闭服务器...")
		if err := server.Close(); err != nil {
			log.Fatalf("服务器关闭失败: %v", err)
		}
	}()

	log.Printf("HTTP服务器启动，监听端口: %s", *port)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("HTTP服务器启动失败: %v", err)
	}

	log.Println("服务器已关闭")
}

// 客户端入口
func runClient() {
	log.Printf("客户端启动，监听目录: %s，服务器: %s，目标目录: %s", *localDir, *serverURL, *targetDir)

	// 测试服务器连接
	if err := testServerConnection(); err != nil {
		log.Fatalf("无法连接到服务器: %v", err)
	}

	// 初始化文件监听器
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		log.Fatalf("无法创建文件监听器: %v", err)
	}
	defer watcher.Close()

	// 测试fsnotify是否正常工作
	log.Printf("文件监听器已创建，准备添加监听目录")

	// 添加监听目录
	if err := addWatchRecursive(*localDir, watcher); err != nil {
		log.Fatalf("无法添加监听目录: %v", err)
	}
	log.Printf("已成功添加监听目录: %s", *localDir)

	// 上传现有文件
	log.Printf("开始上传现有文件")
	if err := uploadExistingFiles(); err != nil {
		log.Printf("上传现有文件时出错: %v", err)
	} else {
		log.Printf("现有文件上传完成")
	}

	// 初始化文件修改时间映射
	fileModTimeMap := make(map[string]time.Time)
	// 初始扫描所有文件的修改时间
	filepath.Walk(*localDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() {
			fileModTimeMap[path] = info.ModTime()
		}
		return nil
	})

	// 启动定期扫描协程，确保所有文件变化都能被检测到
	quit := make(chan struct{})
	go func() {
		ticker := time.NewTicker(time.Duration(*interval) * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				logInfo("开始定期扫描文件变化...")
				// 扫描所有文件
				filepath.Walk(*localDir, func(path string, info os.FileInfo, err error) error {
					if err != nil {
						return err
					}
					if !info.IsDir() {
						// 检查文件是否被修改
						if modTime, exists := fileModTimeMap[path]; exists {
							if info.ModTime().After(modTime) {
								// 文件被修改，上传
								logInfo("[SCAN] 检测到文件修改: %s", path)
								if err := uploadFile(path); err != nil {
									log.Printf("扫描后上传文件失败: %s, 错误: %v", path, err)
								} else {
									logInfo("扫描后上传文件成功: %s", path)
									// 更新修改时间
									fileModTimeMap[path] = info.ModTime()
								}
							}
						} else {
							// 新文件，添加到映射
							fileModTimeMap[path] = info.ModTime()
						}
					}
					return nil
				})
				logInfo("定期扫描文件变化完成")
			case <-quit:
				return
			}
		}
	}()

	// 处理文件变化
	logInfo("开始监听文件变化...")
	logInfo("等待文件事件...")

	for {
		select {
		case event, ok := <-watcher.Events:
			if !ok {
				log.Println("文件监听器事件通道已关闭")
				close(quit)
				return
			}

			// 打印所有事件，方便调试
			logInfo("[EVENT] %s: %s", event.Op, event.Name)

			// 忽略临时文件
			if filepath.Ext(event.Name) == ".swp" || filepath.Base(event.Name)[0] == '.' {
				log.Printf("[IGNORE] %s: 临时文件或隐藏文件", event.Name)
				continue
			}

			// 处理不同事件类型
			switch {
			case event.Op&fsnotify.Create == fsnotify.Create:
				logInfo("[CREATE] %s", event.Name)
				// 检查是否为目录
				if info, err := os.Stat(event.Name); err == nil && info.IsDir() {
					// 添加新目录到监听
					if err := addWatchRecursive(event.Name, watcher); err != nil {
						log.Printf("无法添加新目录到监听: %s, 错误: %v", event.Name, err)
					} else {
						logInfo("已添加新目录到监听: %s", event.Name)
					}
				} else {
					// 上传文件
					if err := uploadFile(event.Name); err != nil {
						log.Printf("上传文件失败: %s, 错误: %v", event.Name, err)
					} else {
						logInfo("上传文件成功: %s", event.Name)
						// 更新修改时间映射
						if info, err := os.Stat(event.Name); err == nil {
							fileModTimeMap[event.Name] = info.ModTime()
						}
					}
				}
			case event.Op&fsnotify.Write == fsnotify.Write:
				logInfo("[WRITE] %s", event.Name)
				// 延迟上传，避免文件未写完
				time.Sleep(100 * time.Millisecond)
				if err := uploadFile(event.Name); err != nil {
					log.Printf("上传文件失败: %s, 错误: %v", event.Name, err)
				} else {
					logInfo("上传文件成功: %s", event.Name)
					// 更新修改时间映射
					if info, err := os.Stat(event.Name); err == nil {
						fileModTimeMap[event.Name] = info.ModTime()
					}
				}
			case event.Op&fsnotify.Remove == fsnotify.Remove:
				logInfo("[REMOVE] %s", event.Name)
				// 从映射中移除
				delete(fileModTimeMap, event.Name)
			case event.Op&fsnotify.Rename == fsnotify.Rename:
				logInfo("[RENAME] %s", event.Name)
				// 原子替换写入时，会先创建新文件，然后重命名替换旧文件
				// 分析文件名，找出可能被替换的原文件
				// 例如：file.txt.new -> file.txt
				oldName := event.Name
				newName := strings.TrimSuffix(oldName, ".new")

				// 延迟一下，确保重命名操作完成
				time.Sleep(100 * time.Millisecond)

				// 检查新文件名是否存在
				if _, err := os.Stat(newName); err == nil {
					// 上传被替换的文件
					if err := uploadFile(newName); err != nil {
						log.Printf("重命名后上传文件失败: %s, 错误: %v", newName, err)
					} else {
						log.Printf("重命名后上传文件成功: %s", newName)
						// 更新修改时间映射
						if info, err := os.Stat(newName); err == nil {
							fileModTimeMap[newName] = info.ModTime()
						}
					}
				} else {
					// 如果新文件不存在，检查目录下的所有文件
					dirPath := filepath.Dir(event.Name)
					filepath.Walk(dirPath, func(path string, info os.FileInfo, err error) error {
						if err != nil {
							return err
						}
						if !info.IsDir() {
							if err := uploadFile(path); err != nil {
								log.Printf("重命名后上传文件失败: %s, 错误: %v", path, err)
							} else {
								// 更新修改时间映射
								fileModTimeMap[path] = info.ModTime()
							}
						}
						return nil
					})
				}
			case event.Op&fsnotify.Chmod == fsnotify.Chmod:
				// 忽略权限变化
				logInfo("[CHMOD] %s (忽略)", event.Name)
			}
		case err, ok := <-watcher.Errors:
			if !ok {
				log.Println("文件监听器错误通道已关闭")
				close(quit)
				return
			}
			log.Printf("监听器错误: %v", err)
		}
	}
}

// ==================== 服务端函数 ====================

// handlePing 处理服务器心跳请求
func handlePing(w http.ResponseWriter, r *http.Request) {
	log.Printf("收到PING请求，来自: %s", r.RemoteAddr)
	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, "pong")
}

// handleUpload 处理文件上传请求
func handleUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		log.Printf("收到非POST请求，来自: %s，方法: %s", r.RemoteAddr, r.Method)
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	log.Printf("收到上传请求，来自: %s", r.RemoteAddr)

	// 解析表单
	r.ParseMultipartForm(32 << 20) // 32MB

	// 获取目标目录
	target := r.FormValue("targetDir")
	if target == "" {
		log.Printf("上传请求缺少targetDir参数，来自: %s", r.RemoteAddr)
		http.Error(w, "Missing targetDir parameter", http.StatusBadRequest)
		return
	}

	// 获取相对路径
	relPath := r.FormValue("relPath")

	// 获取文件
	file, handler, err := r.FormFile("file")
	if err != nil {
		log.Printf("无法获取上传文件，来自: %s，错误: %v", r.RemoteAddr, err)
		http.Error(w, "Unable to get file", http.StatusBadRequest)
		return
	}
	defer file.Close()

	// 创建目标文件路径
	var targetPath string
	if relPath != "" {
		// 直接使用客户端指定的target目录和相对路径构建目标路径
		targetPath = filepath.Join(target, relPath)
	} else {
		// 兼容旧版本，直接使用客户端指定的target目录和文件名
		targetPath = filepath.Join(target, handler.Filename)
	}
	targetDirPath := filepath.Dir(targetPath)

	// 确保目标目录存在
	if err := os.MkdirAll(targetDirPath, 0755); err != nil {
		log.Printf("无法创建目标目录: %s，来自: %s，错误: %v", targetDirPath, r.RemoteAddr, err)
		http.Error(w, "Unable to create target directory", http.StatusInternalServerError)
		return
	}

	// 创建目标文件
	dst, err := os.Create(targetPath)
	if err != nil {
		log.Printf("无法创建目标文件: %s，来自: %s，错误: %v", targetPath, r.RemoteAddr, err)
		http.Error(w, "Unable to create target file", http.StatusInternalServerError)
		return
	}
	defer dst.Close()

	// 写入文件
	if _, err := dst.ReadFrom(file); err != nil {
		log.Printf("无法写入文件: %s，来自: %s，错误: %v", targetPath, r.RemoteAddr, err)
		http.Error(w, "Unable to write file", http.StatusInternalServerError)
		return
	}

	log.Printf("文件上传成功: %s -> %s，来自: %s，大小: %d bytes", relPath, targetPath, r.RemoteAddr, handler.Size)
	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, "File uploaded successfully")
}

// ==================== 客户端函数 ====================

// testServerConnection 测试服务器连接
func testServerConnection() error {
	log.Printf("测试服务器连接: %s", *serverURL)
	resp, err := http.Get(*serverURL + "/ping")
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("服务器返回错误状态码: %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	if string(body) != "pong" {
		return fmt.Errorf("服务器返回意外响应: %s", string(body))
	}

	log.Println("已连接到服务器")
	return nil
}

func logInfo(format string, v ...any) {
	if *verbose {
		log.Printf(format, v...)
	}
}

// addWatchRecursive 递归添加目录到监听器，忽略特定目录
func addWatchRecursive(dir string, watcher *fsnotify.Watcher) error {
	return filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// 直接检查当前目录
		baseName := filepath.Base(path)

		// 检查是否在忽略目录列表中
		for _, ignoreDir := range ignoreDirList {
			if baseName == ignoreDir {
				logInfo("[IGNORE] %s: 忽略目录", path)
				return filepath.SkipDir
			}
		}

		// 忽略隐藏目录（以.开头）
		if baseName[0] == '.' && baseName != "." {
			logInfo("[IGNORE] %s: 隐藏目录", path)
			return filepath.SkipDir
		}

		if info.IsDir() {
			if err := watcher.Add(path); err != nil {
				logInfo("添加监听失败: %s, 错误: %v，继续处理", path, err)
				// 忽略错误，继续遍历目录树
			} else {
				logInfo("已添加监听: %s", path)
			}
		}
		return nil
	})
}

// uploadExistingFiles 上传现有文件
func uploadExistingFiles() error {
	log.Println("开始上传现有文件...")
	return filepath.Walk(*localDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// 如果是目录，检查是否需要忽略
		if info.IsDir() {
			baseName := filepath.Base(path)

			// 检查是否在忽略目录列表中
			for _, ignoreDir := range ignoreDirList {
				if baseName == ignoreDir {
					log.Printf("[IGNORE] %s: 忽略目录，跳过上传", path)
					return filepath.SkipDir
				}
			}

			// 忽略隐藏目录（以.开头）
			if baseName[0] == '.' && baseName != "." {
				log.Printf("[IGNORE] %s: 隐藏目录，跳过上传", path)
				return filepath.SkipDir
			}
		} else {
			// 上传文件
			if err := uploadFile(path); err != nil {
				log.Printf("上传现有文件失败: %s, 错误: %v", path, err)
				// 继续上传其他文件
			}
		}
		return nil
	})
}

// uploadFile 上传文件到服务器，保持相对路径
func uploadFile(filePath string) error {
	// 打开文件
	file, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer file.Close()

	// 获取文件信息
	fileInfo, err := file.Stat()
	if err != nil {
		return err
	}

	// 获取相对路径
	relPath, err := filepath.Rel(*localDir, filePath)
	if err != nil {
		return err
	}

	// 创建multipart表单
	var b bytes.Buffer
	w := multipart.NewWriter(&b)

	// 添加目标目录字段
	if err := w.WriteField("targetDir", *targetDir); err != nil {
		return err
	}

	// 添加相对路径字段
	if err := w.WriteField("relPath", relPath); err != nil {
		return err
	}

	// 添加文件字段
	fw, err := w.CreateFormFile("file", filepath.Base(relPath))
	if err != nil {
		return err
	}

	// 复制文件内容
	if _, err := io.Copy(fw, file); err != nil {
		return err
	}

	// 关闭multipart writer
	w.Close()

	// 发送请求
	req, err := http.NewRequest("POST", *serverURL+"/upload", &b)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())

	client := &http.Client{
		Timeout: 30 * time.Second,
	}

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	// 读取响应
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("服务器返回错误状态码: %d, 响应: %s", resp.StatusCode, string(respBody))
	}

	// 打印上传成功信息
	log.Printf("[UPLOAD SUCCESS] %s -> %s/%s (%d bytes)", filePath, *targetDir, relPath, fileInfo.Size())

	return nil
}
