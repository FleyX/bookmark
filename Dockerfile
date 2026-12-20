# 发布前在同一 checkout 执行 mvn clean install 和 pnpm build。
# 两种架构复用同一份 jar、网页和插件源码，仅运行时随目标平台变化。
FROM node:24-slim AS node
FROM eclipse-temurin:25-jre
RUN apt-get update && apt-get install -y --no-install-recommends nginx zip \
    && rm -rf /var/lib/apt/lists/*
COPY --from=node /usr/local/bin/node /usr/local/bin/node

WORKDIR /opt/app
COPY deploy/application-prd.properties config/
COPY deploy/nginx.conf.template deploy/entrypoint.sh ./
COPY scripts/package-plugin.sh scripts/package-plugin.mjs scripts/
COPY 浏览器插件/bookmarkBrowserPlugin/ 浏览器插件/bookmarkBrowserPlugin/
COPY bookmark_front/dist/ bookmark_front/public/
COPY bookMarkService/web/target/bookmark-web-1.0-SNAPSHOT.jar service.jar

EXPOSE 8080
ENTRYPOINT ["bash", "/opt/app/entrypoint.sh"]
HEALTHCHECK --interval=20s --timeout=5s --start-period=90s --retries=3 \
    CMD node -e 'fetch("http://127.0.0.1:"+(process.env.BOOKMARK_PORT || 8080)+"/bookmark/api/common/config/global").then(r=>r.json()).then(body=>process.exit(body.code===1?0:1))'
