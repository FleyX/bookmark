# 签签世界 · Bookmark

[Try it online](https://bm.fleyx.com) · [简体中文](README.md) · [User guide](HELP.md) · [Changelog](CHANGELOG.md)

Keep one searchable bookmark library across browsers and devices. Import browser HTML or OneEnv backups, organize nested folders, pin links to your home page and export your bookmarks as HTML. Search by title, URL or folder path. Chinese titles also support full pinyin and initials.

![Bookmark manager with sample folders for development, reading and travel](docs/images/bookmarks.png)

## Quick start

The first integrated image is pending release. Check [GitHub Releases](https://github.com/FleyX/bookmark/releases) for a version that ships it before starting. Existing installations should follow the [migration guide](docs/upgrade.md).

On Linux AMD64 or ARM64 with Docker and Compose v2 or newer, download [docker-compose.yml](docker-compose.yml) and [.env.example](.env.example) from the **same release tag** into an empty directory. Run these commands there.

```sh
cp .env.example .env
chmod 600 .env
```

Edit `.env`. Run `openssl rand -hex 32` separately for `JWT_SECRET`, `MYSQL_ROOT_PASSWORD` and `MYSQL_PASSWORD`. Generate `INITIAL_ADMIN_PASSWORD` with `openssl rand -hex 9`. For remote access, set `BOOKMARK_HOST` to your public origin, including any nonstandard port. The default is `docker.io/fleyx/bookmark:latest`. See [deployment](DEPLOY.md) for version pinning, the Alibaba Cloud registry and backups.

```sh
docker compose up -d --wait
```

[Sign in locally](http://localhost:8080/public/login) as `admin` using your initial password. Change it in your profile, clear `INITIAL_ADMIN_PASSWORD` and rerun the startup command.

## Chrome extension

Open **关于** (About) at `/public/about` on **your own site**. Download and unzip the extension. Enable Developer mode at `chrome://extensions`, choose **Load unpacked**, select the folder containing `manifest.json` and sign in from the toolbar. Use the context menu to save pages or press **Alt+Shift+K** to open the side panel. Folder sync is optional. Back up both sides before choosing an overwrite option.

## Project resources

The detailed guides are in Chinese. [Contribute](CONTRIBUTING.md) · [Local development](docs/development.md) · [Release workflow](docs/release-workflow.md) · [Issues](https://github.com/FleyX/bookmark/issues) · [Report a vulnerability privately](SECURITY.md) · [MIT license](LICENSE)
