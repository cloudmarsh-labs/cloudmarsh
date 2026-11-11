FROM node:24-bookworm-slim

ARG DSH_VERSION=0.2.1-rc.2
ARG PLATFORM_REPO_URL=https://github.com/cloudmarsh-labs/cloudmarsh.git
ARG PLATFORM_REPO_REF=master
ENV NODE_ENV=production \
    DSH_BIN=dsh \
    DSH_AGENT_PROFILE=acp \
    DSH_HOME=/data/dsh-home \
    WORKSPACE_ROOT=/data/workspaces \
    SKILLS_DIR=/app/skills \
    PORT=8080

RUN apt-get update \
    && apt-get install -y --no-install-recommends git openssh-client ca-certificates curl \
    && rm -rf /var/lib/apt/lists/* \
    && npm install -g --no-audit --no-fund "@deepseek-ai/dsh@${DSH_VERSION}" \
    && npm cache clean --force

WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci --omit=dev --no-audit --no-fund && npm cache clean --force
COPY src ./src
COPY bin ./bin
COPY skills ./skills
COPY *.md ./

# The platform source is read-only reference material for the agent. It is cloned
# at build time with the builder's SSH agent; no key is kept in the image.
RUN --mount=type=ssh mkdir -p /app/platform-src \
    && GIT_SSH_COMMAND='ssh -o StrictHostKeyChecking=accept-new' \
       git clone --depth 1 --branch "${PLATFORM_REPO_REF}" "${PLATFORM_REPO_URL}" /app/platform-src \
    && rm -rf /app/platform-src/.git

RUN chmod +x /app/bin/lakehouse-agent \
    && ln -s /app/bin/lakehouse-agent /usr/local/bin/lakehouse-agent \
    && ln -s /app/bin/platform-api /usr/local/bin/platform-api \
    && useradd --create-home --uid 10001 --shell /usr/sbin/nologin dsh \
    && mkdir -p /data/dsh-home /data/workspaces \
    && chown -R dsh:dsh /data /app
USER dsh

EXPOSE 8080
HEALTHCHECK --interval=15s --timeout=3s --start-period=20s --retries=5 \
  CMD node -e "fetch('http://127.0.0.1:'+(process.env.PORT||8080)+'/healthz').then(r=>process.exit(r.ok?0:1)).catch(()=>process.exit(1))"

CMD ["node", "src/server.mjs"]
