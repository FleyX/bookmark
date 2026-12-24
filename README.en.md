# 签签世界 · Bookmark

[Try it online](https://bm.148481.xyz) · [简体中文](README.md) · [User guide](HELP.md) · [Changelog](CHANGELOG.md)

Keep one searchable bookmark library across browsers and devices. Import browser HTML or OneEnv backups, organize nested folders, pin links to your home page and export your bookmarks as HTML. Search by title, URL or folder path. Chinese titles also support full pinyin and initials.

![Bookmark manager with sample folders for development, reading and travel](docs/images/bookmarks.png)

## Quick start

A single Go process serves the web app, API, uploads, extension and icons. PostgreSQL 16 or later is the only external dependency. Compose defaults to 18.

**Running 1.x?** Pause automatic updates and follow the [1.x to 2.0.0 migration guide](docs/deployment/upgrade-from-1x.md) to move to a separate site. Do not pull `latest` or replace the image in the old deployment. Switching back after accepting writes loses those changes. For 2.x sites, see [routine upgrades](docs/deployment/upgrade.md).

For a new site, confirm a Go release is available on [GitHub Releases](https://github.com/FleyX/bookmark/releases). Development builds keep the previous version numbers. On Linux AMD64 or ARM64 with Docker and Compose v2, download docker-compose.yml from that release tag into an empty directory. Run `chmod 600 docker-compose.yml`. Pin the matching image tag without the v prefix. Fill in separate secrets for JWT signing, the initial admin password (6–18 ASCII letters, digits or underscores) and PostgreSQL. Set `BOOKMARK_HOST` to your browser’s origin. See [deployment](DEPLOY.md) for external PostgreSQL and standalone builds. Run the following in the deployment directory.

```sh
docker compose up -d --wait
```

[Sign in locally](http://localhost:8080/public/login) as `admin` using your initial password. Change it in your profile, clear `admin-password` at the top of the file and rerun the startup command.

## Chrome extension

Open **关于** (About) at `/public/about` on **your own site**. Download and unzip the extension. Enable Developer mode at `chrome://extensions`, choose **Load unpacked**, select the folder containing `manifest.json` and sign in from the toolbar. Use the context menu to save pages or press **Alt+Shift+K** to open the side panel. Folder sync is optional. Back up both sides before choosing an overwrite option.

## Project resources

The detailed guides are in Chinese. [Contribute](CONTRIBUTING.md) · [Local development](docs/development/README.md) · [Release workflow](docs/deployment/release.md) · [Issues](https://github.com/FleyX/bookmark/issues) · [Report a vulnerability privately](SECURITY.md) · [MIT license](LICENSE)
