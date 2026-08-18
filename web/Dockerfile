FROM node:20-alpine AS deps
WORKDIR /app
COPY package.json package-lock.json* ./
RUN npm install --include=dev --no-audit --no-fund

FROM node:20-alpine AS build
WORKDIR /app
# Next.js inlines NEXT_PUBLIC_* into the client bundle at build time, so these
# have to be present here — supplying them only as container environment leaves
# the browser with the compile-time defaults (localhost) and breaks the API and
# WebSocket calls made from the page.
ARG NEXT_PUBLIC_API_URL
ARG NEXT_PUBLIC_WS_URL
ARG NEXT_PUBLIC_EVM_RPC
ARG NEXT_PUBLIC_EXPLORER_URL
ARG NEXT_PUBLIC_CHAIN_NAME
ENV NEXT_TELEMETRY_DISABLED=1 \
    NEXT_PUBLIC_API_URL=${NEXT_PUBLIC_API_URL} \
    NEXT_PUBLIC_WS_URL=${NEXT_PUBLIC_WS_URL} \
    NEXT_PUBLIC_EVM_RPC=${NEXT_PUBLIC_EVM_RPC} \
    NEXT_PUBLIC_EXPLORER_URL=${NEXT_PUBLIC_EXPLORER_URL} \
    NEXT_PUBLIC_CHAIN_NAME=${NEXT_PUBLIC_CHAIN_NAME}
COPY --from=deps /app/node_modules ./node_modules
COPY . .
RUN npm run build

FROM node:20-alpine AS runner
WORKDIR /app
ENV NODE_ENV=production NEXT_TELEMETRY_DISABLED=1
COPY --from=build /app/.next ./.next
COPY --from=build /app/public ./public
COPY --from=build /app/node_modules ./node_modules
COPY --from=build /app/package.json ./package.json
COPY --from=build /app/next.config.* ./
COPY --from=build /app/i18n ./i18n
COPY --from=build /app/messages ./messages
EXPOSE 3000
CMD ["npm","run","start"]
