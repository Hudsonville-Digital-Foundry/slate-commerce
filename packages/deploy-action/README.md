# Deploy to Slate

A GitHub Action that puts a finished static site online on your [Slate](https://slate.hudsonvilledigital.com) server.

```yaml
- uses: Hudsonville-Digital-Foundry/slate-commerce/packages/deploy-action@v0.1.0-beta.11
  with:
    url: https://shop.example.com
    key: ${{ secrets.SLATE_KEY }}
```

| Input | |
| :-- | :-- |
| `url` | The address that Slate's admin is on |
| `key` | An [API key](../../docs/admin-api.md#keys) with only the `write_site` scope |
| `folder` | What your build makes, with `index.html` at the top. `dist` unless you change it. |
| `note` | What the admin shows next to the release. The commit's title and number, unless you change it. |

The output `release` is the number of the release.

It needs a runner with Linux or macOS. [Deploying from GitHub](../../docs/deploying-from-github.md) has a whole workflow, and what to do with GitLab and others.
