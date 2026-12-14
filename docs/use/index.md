---
title: "使用方法"
layout: doc
outline: deep
lastUpdated: true
---

# 使用方法

系统本身开箱即用。

你可以通过设置环境变量/命令行参数/配置文件进行配置。
如果你要使用配置文件，请下载[config.example.yaml](https://raw.githubusercontent.com/MartialBE/one-api/main/config.example.yaml)，重命名为`config.yaml`，放在程序同目录下。

等到系统启动后，使用 `root`(默认密码：123456) 登录系统并做进一步的配置。

## Smart Admin Center 登录

1. 在 Done Hub 系统设置中保存浏览器访问本站的服务器地址，例如 `https://hub.example.com`。
2. 在 Smart Admin Center 的认证客户端中创建 OAuth2 应用。登记完整回调地址 `https://hub.example.com/oauth/smart-admin-center`，勾选 `openid`、`profile`、`phone` 和 `email`，保留 PKCE 和 nonce 校验。升级已有客户端时也要补勾联系方式范围。
3. 在 Done Hub 的「配置 Smart Admin Center 登录」中填入签发者地址、客户端 ID 和密钥。选择「自动注册联系方式」并保存。默认同时请求 `phone` 和 `email`，也可仅请求其中一项。认证中心仅支持 `openid profile` 时，请选择「关闭自动注册」，已有绑定仍可登录。签发者地址应与发现文档的 `issuer` 完全一致，浏览器与 Hub 后端都需要能访问它。使用 Docker 时，容器内的 `127.0.0.1` 指向容器自身。
4. 在「第三方登录」中启用 Smart Admin Center。登录页会出现「使用 Smart Admin Center 登录」。

**已有 Hub 账号请先绑定。** 用原方式登录，在个人设置的账号绑定页选择 Smart Admin Center。新渠道通过签发者和 `sub` 识别用户，与通用 OIDC 独立。原有 OIDC 绑定和同名账号不会自动关联。解绑前请保留其他可用登录方式。

首次登录时，Hub 按站点注册和邀请码设置创建普通账号，优先使用有效手机号，缺少有效手机号时使用邮箱。两者都不可用时请先在认证中心补全资料。所选联系方式已被占用时，请先登录原账号并绑定。已有绑定再次登录时，Hub 会保留本地修改的联系方式。

- 手机号支持 11 位大陆手机号码，可带 `+86`。在「个人设置」中可修改或清空手机号，管理员也可通过用户管理页查询和编辑。手机号仅用作联系资料。
- 邮箱注册遵循本站邮箱域名白名单。认证中心返回的注册邮箱会标记为待验证。请在「个人设置」的账号绑定页验证邮箱，完成后才能通过该邮箱找回密码。

## API 调用

在`渠道`页面中添加你的 API Key，之后在`令牌`页面中新增访问令牌。

之后就可以使用你的令牌访问 One Hub 了。

### OpenAI API

使用方式与 [OpenAI API](https://platform.openai.com/docs/api-reference/introduction) 一致。

你需要在各种用到 OpenAI API 的地方设置 API Base 为你的 One Hub 的部署地址，例如：`https://api.onehub.cn`，API Key 则为你在 One API 中生成的令牌。

::: warning 注意
具体的 API Base 的格式取决于你所使用的客户端，请尝试如下地址：

- `https://api.onehub.cn`
- `https://api.onehub.cn/v1`
- `https://api.onehub.cn/v1/chat/completions`
  :::

#### 使用示例

```bash
curl --request POST \
    --url https://api.onehub.cn/v1/chat/completions \
    --header 'Authorization: Bearer sk-替换为你的key' \
    -H "Content-Type: application/json" \
    --data '{
      "model": "gpt-4o-mini",
      "messages": [
          {
              "role": "user",
              "content": "hi~"
          }
      ]
  }'
```

### Claude API

使用方式与 [Claude API](https://docs.anthropic.com/en/api/messages) 一致。

你需要在各种用到 Claude API 的地方设置 API Base 为你的 One Hub 的部署地址，例如：`https://claude.xxxx.cn/claude`，API Key 则为你在 One API 中生成的令牌。

#### 使用示例

```bash
curl --request POST \
    --url https://api.onehub.cn/claude/v1/messages \
    -H "Content-Type: application/json" \
    -H "x-api-key: sk-替换为你的key" \
    --data '{
  "model": "claude-3-haiku-20240307",
  "max_tokens": 1024,
  "messages": [
    {
      "role": "user",
      "content": "hi~"
    }
  ]
}'
```

### Gemini API

你需要在各种用到 Gemini API 的地方设置 API Base 为你的 One Hub 的部署地址，例如：`https://api.onehub.cn/gemini`，API Key 则为你在 One API 中生成的令牌。

#### 使用示例

```bash
curl --request POST \
  --url https://api.onehub.cn/gemini/v1alpha/models/gemini-2.0-pro-exp:generateContent \
  --header 'Content-Type: application/json' \
  --header 'x-goog-api-key: sk-替换为你的key' \
  --data '{
	"contents": [

		{
			"role": "user",
			"parts": [
				{
					"text": "hi~"
				}
			]
		}
	]
}'
```
