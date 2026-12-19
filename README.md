# 红外温度解析（Go 重构版）

将原 Python 热成像解析工具（`tk_gui.py` + `no_gui.py` + `pic_plot.py` + `thermal_parser`）
用 Go 完整重写，输出单目录可拷贝的程序。**不监听任何 TCP 端口**，无第三方 Go 依赖，
GUI 与对话框均通过 Win32 API（`syscall`）直接调用。

## 一、运行环境

- 操作系统：Windows x64（DJI Thermal SDK 为 x64 DLL）
- 无需安装 Go、Python 或其他运行库；将整个 `dist` 目录拷贝到目标机器即可运行
- 解析结果在系统默认浏览器中以 `file://` 方式打开（不依赖内网、不建网络服务）

## 二、两种入口

| 调用方式 | 行为 | 适用场景 |
|---|---|---|
| `红外温度解析.exe`（无参数） | 弹出原生 Win32 窗口，可把 JPG 拖进窗口，或点「选择图片」，再点「启动解析」 | 手动选图、查看 |
| `红外温度解析.exe <图片路径>` | 直接解析并在浏览器打开热力图，不弹选择窗口 | HoneyView 快捷键、拖拽 bat 调用 |

### 快捷启动（bat）

- **双击 `红外温度解析.bat`** → 弹出原生窗口，拖图片进去或按钮选文件
- **把 JPG 拖到 `红外温度解析 - nogui.bat`** → 直接出热力图
- **HoneyView 配置**：在 HoneyView 快捷键/外部程序里把目标指向 `红外温度解析.exe`，
  程序会把当前图片路径作为命令行参数传入，等价于 nogui 模式

> 说明：`_T_` 结尾的是红外热成像图（可解析），`_V_` 结尾的是可见光图（无测温矩阵，
> 程序会报错），请只选择红外图片。

## 三、热力图交互（与原 `pic_plot.py` 一致）

| 操作 | 效果 |
|---|---|
| 滚轮 | 以鼠标为中心缩放 |
| 鼠标中键拖拽 | 平移视图 |
| 左键单击像素 | 单点测温（青色标记） |
| 左键拖拽框选 | 标注区域最高温（黄色） |
| 右键拖拽框选 | 标注区域最低温（紫色） |
| 底部按钮 | 清除全部 / 撤销上一组 / 重置视图 |

## 四、工作原理

1. Go 通过 `syscall` 加载 DJI Thermal SDK（`libdirp.dll` 及其 11 个运行时依赖），
   调用 `dirp_create_from_rjpeg` → `dirp_measure_ex`，读出 **640×512** 的 float32 温度矩阵（℃）。
2. 测温参数直接使用 R-JPEG 内嵌的测量参数（对应原 Python 的 `m2ea_mode=true`），
   不再依赖 exiftool。
3. 原生窗口用 Win32 API 创建（`RegisterClassExW` / `CreateWindowExW`），
   `WM_DROPFILES` 接收拖入文件；文件选择框用 `GetOpenFileNameW`。
4. 解析后在 exe 同目录写出 `thermal_data.js`（温度矩阵 + 极值/中位数）和
   `viewer.html`，用默认浏览器 `file://` 打开；热力图渲染与上述交互全部在
   浏览器 Canvas 中完成。
5. 运行时在 exe 同目录生成 `viewer.html`、`thermal_data.js`、`preview.jpg`，
   属临时产物，可随时删除，不影响程序。

## 五、目录结构

```
dist/
├── 红外温度解析.exe              # 编译好的主程序（Windows GUI，无黑窗）
├── 红外温度解析.bat              # 双击弹 GUI 窗口
├── 红外温度解析 - nogui.bat      # 拖图片直接解析
├── libdirp.dll                   # DJI SDK 主库（程序按此定位）
├── libv_dirp.dll / libv_iirp.dll / libv_girp.dll / libv_hirp.dll
├── libexif.dll / libiconv-2.dll / libintl-8.dll
├── MicroIA_Release_x64.dll / MicroJPEG_Release_x64.dll / MicroTA_Release_x64.dll
├── libv_list.ini
└── src/                          # Go 源码（重新编译用）
    ├── go.mod
    ├── main.go                   # 入口参数分流、数据写入、浏览器打开
    ├── win_gui.go                # Win32 原生窗口（拖拽/按钮/布局）
    ├── dialog_windows.go          # MessageBox + GetOpenFileNameW
    ├── dialog_other.go            # 非 Windows 平台 stub
    ├── internal/thermal/
    │   ├── dji_windows.go         # syscall 调 libdirp.dll（Windows）
    │   └── dji_other.go           # 非 Windows 平台 stub
    └── web/view.html              # 热力图渲染页（go:embed 进 exe）
```

## 六、重新编译

环境要求：Go 1.23+（Windows x64）。

```powershell
cd dist\src
# 普通编译（带控制台，便于调试）
go build -o ..\红外温度解析.exe .

# 发布版（隐藏控制台窗口、去除调试符号，与本包一致）
go build -ldflags="-H windowsgui -s -w" -o ..\红外温度解析.exe .
```

> `web/view.html` 通过 `//go:embed` 嵌入 exe，编译时会一并打包；
> DLL 不进 exe，必须与 exe 放在同一目录（或放在程序向上可追溯到的 `plugins/` 目录下）。

## 七、测试基准（与原 Python 脚本逐位核对）

| 样例图 | 分辨率 | min ℃ | max ℃ | median ℃ |
|---|---|---|---|---|
| DJI_20260717091637_0002_T_庙湾支线#26开关.JPG | 512×640 | 28.657190 | 46.981285 | 35.253716 |
| DJI_20260717092016_0005_T_庙湾支线#26开关.JPG | 512×640 | 30.403772 | 49.825829 | 33.701347 |

## 八、部署与注意事项

1. **DLL 必须与 exe 同目录**（本包已放好）；缺失时程序弹窗提示找不到 `libdirp.dll`。
2. 程序不创建本地 TCP 服务、不开监听端口，符合内网受限环境要求。
3. 解析结果通过默认浏览器打开；若浏览器拦截本地 `file://` 页面，请在浏览器设置中允许。
4. 仅支持 DJI 大疆热成像 R-JPEG；其他格式或纯可见光图片无法得到温度矩阵。
5. 拷贝部署时请整体拷贝 `dist` 目录，不要只单独复制 exe。
