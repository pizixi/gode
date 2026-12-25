package demo

import (
	"strings"

	"gode/internal/workspace"
)

// routerSrc 是设计稿里 IDE 编辑器显示的 router.rs(工作区版本:已修复)。
const routerSrc = `use std::collections::HashMap;

/// 路由表:路径 → 处理器
pub struct Router {
    routes: HashMap<String, Handler>,
    fallback: Option<Handler>,
}

impl Router {
    /// 注册一条路由,路径先归一化
    pub fn add(&mut self, path: &str, h: Handler) {
        let key = normalize(path);
        self.routes.insert(key, h);
    }

    /// 匹配路径:忽略大小写与末尾斜杠
    pub fn match_path(&self, path: &str) -> Option<&Handler> {
        let key = normalize(path);
        self.routes.get(&key).or(self.fallback.as_ref())
    }
}

fn normalize(path: &str) -> String {
    path.trim_end_matches('/').to_ascii_lowercase()
}
`

// RouterHead 是 router.rs 在 HEAD 里的版本(差异标签的左侧)。
const routerHead = `use std::collections::HashMap;

/// 路由表:路径 → 处理器
pub struct Router {
    routes: HashMap<String, Handler>,
    fallback: Option<Handler>,
}

impl Router {
    /// 注册一条路由,路径先归一化
    pub fn add(&mut self, path: &str, h: Handler) {
        let key = normalize(path);
        self.routes.insert(key, h);
    }

    /// 匹配路径:忽略大小写与末尾斜杠
    pub fn match_path(&self, path: &str) -> Option<&Handler> {
        self.routes.get(path)
    }
}

fn normalize(path: &str) -> String {
    path.trim_end_matches('/').to_ascii_lowercase()
}
`

// Sandbox 返回演示用的沙盒项目 router-demo(内存文件系统)。
func Sandbox() *workspace.Mem {
	files := map[string]string{
		CompletionPath:  CompletionSource,
		"src/router.rs": routerSrc,
		"src/main.rs": `mod router;
mod server;

fn main() {
    let app = server::build();
    app.serve("127.0.0.1:8080");
}
`,
		"src/server.rs": `use crate::router::Router;

pub struct Server {
    router: Router,
}

pub fn build() -> Server {
    Server { router: Router::default() }
}
`,
		"src/handlers/mod.rs":   "pub mod users;\n",
		"src/handlers/users.rs": "pub fn list() -> &'static str {\n    \"[]\"\n}\n",
		"tests/router_test.rs": `use router_demo::router::Router;

#[test]
fn matches_ignoring_case() {
    let r = router();
    assert!(r.match_path("/Users").is_some());
    assert!(r.match_path("/users").is_some());
}

#[test]
fn matches_trailing_slash() {
    assert!(router().match_path("/users/").is_some());
}
`,
		"tests/case_test.rs": "#[test]\nfn upper_and_lower_match() {\n    assert!(true);\n}\n",
		"docs/routing.md":    "# 路由匹配\n\n路径匹配忽略大小写与末尾斜杠。\n",
		// Markdown 所见即所得示例包含正文、表格、章节链接和带 YAML 头的规则文件。
		"docs/guide.md": "# 快速上手\n\n路由库只做一件事:**把路径匹配到处理函数**,忽略大小写与末尾斜杠。\n\n## 安装\n\n- 在 `Cargo.toml` 里加入依赖\n- 运行 `cargo build`\n\n```rust\nlet r = Router::default();\n```\n\n## 待办\n\n- [x] 大小写不敏感\n- [ ] 通配符路径\n\n> 提示:详见 [路由匹配](routing.md)。\n",
		// 非文本文件查看器的演示数据:CSV 表格(含引号 / 中文)、SVG 图片、二进制占位(带 NUL,走「二进制文件」提示)
		"data/sales.csv":            "地区,产品,数量,单价,备注\n华东,Mini 路由,42,199.5,\"含逗号, 与引号\"\"\"\n华南,Mini 路由,18,199.5,\n华北,Mini 网关,7,899,待补货\n西南,Mini 网关,0,899,\n",
		"data/long-fields.csv":      "接口,说明\nGET /users,\"筛选条件包含逗号、英文引号\"\"和换行：\n" + strings.Repeat("翻段后仍可查看完整说明。", 150) + "末尾标记\"\nPOST /users,\n",
		"data/empty.csv":            "",
		"docs/large-table.md":       "# 大表格\n\n| 接口 | 说明 |\n| --- | --- |\n| GET | " + strings.Repeat("很长的字段。", 300) + "末尾标记 |\n",
		"docs/table-wide.md":        "# 发布记录\n\n| 名称 | 类型 | 负责人 | 版本 | 日期 | 目标 | 任务 | 状态 | 备注 | 校验 | 分支 | 链接 |\n|---|---|---|---:|---|---|---|:---:|---|---|---|---|\n| 服务端 | Go | 开发组 | 1.2 | 周五 | 本地 | 回归 | 完成 | **已确认** | 通过 | main | [说明](guide.md) |\n",
		"docs/table-empty.md":       "# 待办事项\n\n| 事项 | 负责人 | 进度 |\n| --- | :---: | ---: |\n",
		"docs/markdown-guide.md":    markdownGuide,
		"docs/markdown-markers.md":  "发布检查\n========\n\n* __核对版本__\n* _确认平台_\n\n阅读**[项目手册](markdown-guide.md)**。\n",
		"docs/交接记录.md":              "# 交接记录\n\n负责人：文档组\n状态：**待复核**\n下一步：检查示例。\n\n> 保留段内换行。\n> 空行仍然分段。\n\n- 核对配置\n  在本地确认结果。\n- 提交变更\n",
		"docs/markdown-notes.md":    "# 引用与脚注\n\n见[项目手册][guide]和脚注[^1]。\n\n[guide]: markdown-guide.md\n[^1]: 引用在整篇文档中解析。\n",
		"docs/markdown-large.md":    "# 长代码示例\n\n~~~text\n" + strings.Repeat("保留缩进：\t这条记录包含完整的内容。\n", 210) + "最后一行\n~~~\n",
		"docs/markdown-empty.md":    "",
		"docs/ops/交接手册.md":          markdownHandoff,
		"docs/ops/changes.markdown": markdownChanges,
		"docs/logo-dark.svg":        `<svg xmlns="http://www.w3.org/2000/svg" width="240" height="160" viewBox="0 0 240 160"><rect width="240" height="160" rx="24" fill="#293653"/><circle cx="84" cy="80" r="40" fill="#4F6BED"/><rect x="132" y="48" width="64" height="64" rx="12" fill="#F5A524"/></svg>`,
		"docs/logo.svg":             `<svg xmlns="http://www.w3.org/2000/svg" width="240" height="160" viewBox="0 0 240 160"><rect width="240" height="160" rx="24" fill="#E8EEFF"/><circle cx="84" cy="80" r="40" fill="#4F6BED"/><rect x="132" y="48" width="64" height="64" rx="12" fill="#F5A524"/></svg>`,
		"data/blob.bin":             "MC\x00\x01\x02\x03",
		"docs/api.md":               "# 接口\n\n| 方法 | 路径 | 说明 |\n| --- | --- | --- |\n| GET | /users | 用户列表 |\n| POST | /users | 新建用户 |\n\n以上接口都返回 JSON。\n",
		"docs/embed.md":             "# 内嵌 HTML\n\n<details>\n<summary>展开</summary>\n\n在预览里编辑折叠段内的正文。\n\n</details>\n\n| 列 | 说明 |\n| --- | --- |\n| a | 点击单元格编辑 |\n",
		".cursor/rules/style.mdc":   "---\ndescription: 代码风格\nglobs: src/**/*.rs\nalwaysApply: false\n---\n\n# 风格\n\n- 公开函数写文档注释\n- 不用 `unwrap()`\n",
		"Cargo.toml": `[package]
name = "router-demo"
version = "0.3.1"
edition = "2021"

[dependencies]
axum = "0.8"
`,
		"README.md": "# router-demo\n\n一个很小的路由库,用来演示 gode。正文里的 `normalize()` 是行内代码。\n\n" +
			"## 接口速查\n\n" +
			"| 方法 | 路径 | 说明 |\n| :--- | :---: | --- |\n" +
			"| `GET` | `/users` | 列出 **全部** 用户,见 [文档](https://example.com) |\n" +
			"| `POST` | `/users/:id` | 新建;`a \\| b` 里的竖线要转义 |\n" +
			"| `DELETE` | - | 一段比较长的说明文字,用来看单元格里会不会折行、整行会不会随内容变高,同时带 `inline_code` 与 *斜体* |\n\n" +
			"## 示例\n\n```go\nfunc main() {\n\t// 注释\n\tfmt.Println(\"hi\", 42)\n}\n```\n",
	}
	for k, v := range B5EditorExtras() {
		files[k] = v
	}
	var empty []string
	if sandboxExtras {
		for k, v := range gitSandboxExtraFiles() {
			files[k] = v
		}
		for k, v := range editorSandboxFiles() {
			if _, ok := files[k]; !ok {
				files[k] = v
			}
		}
		empty = editorEmptyDirs()
	}
	m := workspace.NewMem("router-demo", files, empty...)
	m.Prefer = []string{"src", "tests", "docs", "demo", "samples", "edge", "data", "assets", "bulk", "deep"}
	return m
}

// GitStatus 是演示项目的工作区状态(与「改动」标签一致)。
func GitStatus() map[string]string {
	st := GitStatusLite()
	for k, v := range ExtraGitStatus() {
		st[k] = v
	}
	return st
}
