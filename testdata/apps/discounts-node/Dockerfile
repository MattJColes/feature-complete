# The discounts app in TypeScript. Its tests run under node --test, which
# runs TypeScript as it is, so the image needs no package at all.
FROM node:24.24.0-alpine
ENV HOME=/tmp NODE_ENV=test
WORKDIR /srv
COPY package.json ./
COPY src ./src
COPY test ./test
USER 65532:65532
CMD ["node", "--test"]
