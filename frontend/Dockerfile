FROM node:22-alpine
WORKDIR /home/node
USER node
COPY --chown=node:node package*.json ./
RUN npm ci
COPY --chown=node:node . .
ARG VITE_AI_MODEL
RUN npm run typecheck && npm run build

EXPOSE 8181
CMD ["npm", "run", "preview", "--", "--host", "0.0.0.0", "--port", "8181", "--strictPort"]
