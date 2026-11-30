# syntax=docker/dockerfile:1

# --- Build stage: type-check and bundle with Vite ---
FROM node:26-alpine AS build
WORKDIR /app

# Install from the lockfile first so dependencies stay cached across
# source-only changes.
COPY package.json package-lock.json ./
RUN npm ci

COPY . .
# `npm run build` = `tsc -b && vite build` (also type-checks the tests).
RUN npm run build

# --- Runtime stage: nginx serves the static bundle and proxies /api ---
FROM nginx:1.29-alpine
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /app/dist /usr/share/nginx/html
EXPOSE 80
