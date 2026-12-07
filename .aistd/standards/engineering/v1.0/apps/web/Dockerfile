FROM node:22.16.0-alpine3.22 AS build
WORKDIR /src
COPY package*.json ./
RUN npm install --no-audit --no-fund
COPY . .
RUN npm run build
FROM caddy:2.10.0-alpine
COPY --from=build /src/dist /usr/share/caddy
