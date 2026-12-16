# The shop demo app: a Next.js storefront built as standalone output, so the
# run image holds node, the traced server files and nothing else.
FROM node:24.24.0-alpine3.25 AS deps
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund

FROM node:24.24.0-alpine3.25 AS build
WORKDIR /app
ENV NEXT_TELEMETRY_DISABLED=1
COPY --from=deps /app/node_modules ./node_modules
COPY . .
RUN npm run build

FROM node:24.24.0-alpine3.25
WORKDIR /app
# HOSTNAME makes the server listen on every interface, not only the
# container's own name. HOME is on the /tmp tmpfs the sandbox mounts.
ENV NODE_ENV=production NEXT_TELEMETRY_DISABLED=1 PORT=3000 HOSTNAME=0.0.0.0 HOME=/tmp
COPY --from=build /app/.next/standalone ./
COPY --from=build /app/.next/static ./.next/static
COPY db ./db
USER node
EXPOSE 3000
CMD ["node", "server.js"]
