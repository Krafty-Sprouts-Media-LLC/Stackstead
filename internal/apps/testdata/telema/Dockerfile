FROM node:24-slim AS deps
WORKDIR /app
COPY package*.json ./
RUN npm ci
FROM node:24-slim
WORKDIR /app
COPY --from=deps /app/node_modules ./node_modules
COPY . .
RUN npx next build
EXPOSE 3000
CMD ["npm", "start"]
