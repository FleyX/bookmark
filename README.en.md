# 签签世界 · Bookmark

[Try it online](https://bm.fleyx.com) · [简体中文](README.md) · [User guide](HELP.md) · [Changelog](CHANGELOG.md)

Keep one searchable bookmark library across browsers and devices. Import browser HTML or OneEnv backups, organize nested folders, pin links to your home page and export your bookmarks as HTML. Search by title, URL or folder path. Chinese titles also support full pinyin and initials.

![Bookmark manager with sample folders for development, reading and travel](docs/images/bookmarks.png)

## Quick start

The first integrated image is pending release. Check [GitHub Releases](https://github.com/FleyX/bookmark/releases) for a version that ships it before starting. Existing installations should follow the [migration guide](docs/upgrade.md).

On Linux AMD64 or ARM64 with Docker and Compose v2 or newer, download [docker-compose.yml](https://github.com/FleyX/bookmark/blob/v1.6.0/docker-compose.yml) from the release tag into an empty directory. Run `chmod 600 docker-compose.yml`. Fill in the four values at the top of the file. Use separate secrets for JWT signing, the initial admin login, MySQL and Redis. The admin password must contain 6–18 letters (A–Z, a–z), digits or underscores. The bundled MySQL root and application accounts share the MySQL password. Keep this file private.

For remote access or a different port, set `BOOKMARK_HOST` to the origin used by your browser. See [deployment](DEPLOY.md) for external MySQL or Redis, version pinning and registry options.

```sh
docker compose up -d --wait
```

[Sign in locally](http://localhost:8080/public/login) as `admin` using your initial password. Change it in your profile, clear `admin-password` at the top of the file and rerun the startup command.

## Chrome extension

Open **关于** (About) at `/public/about` on **your own site**. Download and unzip the extension. Enable Developer mode at `chrome://extensions`, choose **Load unpacked**, select the folder containing `manifest.json` and sign in from the toolbar. Use the context menu to save pages or press **Alt+Shift+K** to open the side panel. Folder sync is optional. Back up both sides before choosing an overwrite option.

## Project resources

The detailed guides are in Chinese. [Contribute](CONTRIBUTING.md) · [Local development](docs/development.md) · [Release workflow](docs/release-workflow.md) · [Issues](https://github.com/FleyX/bookmark/issues) · [Report a vulnerability privately](SECURITY.md) · [MIT license](LICENSE)
