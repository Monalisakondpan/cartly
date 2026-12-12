# syntax=docker/dockerfile:1

# ---- build: compile the React app ----
FROM node:22-alpine AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
# The API address is baked into the bundle at build time.
ARG VITE_API_URL=http://localhost:8080
ENV VITE_API_URL=$VITE_API_URL
RUN npm run build
# The Content Security Policy allows exactly this API origin, e.g. https://api.example.com
RUN API_ORIGIN=$(node -p "new URL(process.env.VITE_API_URL).origin") \
 && sed "s|__API_ORIGIN__|$API_ORIGIN|g" security-headers.conf > /app/security-headers.built.conf \
 && ! grep -q __API_ORIGIN__ /app/security-headers.built.conf

# ---- run: static files served by nginx as a non-root user ----
FROM nginxinc/nginx-unprivileged:1.27-alpine
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /app/security-headers.built.conf /etc/nginx/security-headers.conf
COPY --from=build /app/dist /usr/share/nginx/html
EXPOSE 8080
