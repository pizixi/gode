package demo

const markdownHandoff = `<div align="center">

<h1>交接手册</h1>

适用于 **所有维护者** · [操作步骤](#操作步骤)

<a href="../logo.svg"><picture>
  <source media="(prefers-color-scheme: dark)" srcset="../logo-dark.svg">
  <img src="../logo.svg" alt="示意图" width="160">
</picture></a>

[![服务状态](https://example.org/images/status.svg)](https://example.org/status)
![文档版本](https://example.net/docs/version.svg)

</div>

<p align="right">维护组 · 交接记录</p>

## 操作步骤

1. 检查工作区。
2. 核对[变更记录][changes]。

<details>
<summary>展开<strong>操作示例</strong></summary>

~~~sh
git status --short
~~~

<details><summary>更多说明</summary>

命令只读取当前状态。

</details>

[changes]: changes.markdown

</details>
`

const markdownChanges = `# 变更记录

<p style="text-align: right">发布小组 · 本周</p>

<details open><summary>命令与输出</summary>

<pre><code class="language-sh">git diff --stat
git status --short</code></pre>

| 变更 | 状态 |
| --- | --- |
| 文档预览 | 可阅读 |

</details>

![部署拓扑（示例缺图）](missing-topology.svg)
`

const markdownGuide = `# 项目手册

这是含有 **粗体**、*斜体*、~~废弃说明~~、` + "`行内代码`" + ` 和[链接](https://mygo.run/zh)的文档。

## 快速开始

~~~go
func main() {
	fmt.Println("文档预览")
}
~~~

### 检查清单

1. 准备环境
   - 安装工具
2. 启动项目

- [x] 完成配置
- [ ] 检查输出

> 配置与示例可以一起阅读。

> [!TIP]
> 窄分栏也可以横向查看完整代码行。

---

## 其他格式

| 类型 | 说明 |
| --- | --- |
| 本地图片 | 以文档所在目录为基准 |

![项目标志](logo.svg)

行内公式 $x^2$ 和块级公式：

$$
E = mc^2
$$

~~~
列一	列二
保留缩进、空行和标点。
~~~

~~~mermaid
flowchart LR
  A[源码] --> B[预览]
~~~
`
