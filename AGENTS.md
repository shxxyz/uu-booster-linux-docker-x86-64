# Git 提交署名

Codex 在本仓库创建提交时，在提交说明末尾使用以下格式署名。以 GPT-6.3 Astra 为例：

```text
Co-authored-by: Codex GPT-6.3 Astra <noreply@openai.com>
```

- 按本次提交实际使用的模型填写名称和版本，保留 `Codex` 前缀和固定邮箱 `noreply@openai.com`。无法确认模型时先询问用户，不要照抄示例或猜测。
- 署名区与提交正文之间空一行。保留其他作者的署名，同一模型只署名一次。
- 不另加 `AI-Model:` 字段或通用的 `Co-authored-by: Codex <noreply@openai.com>` 署名。
