FROM node:24-alpine

WORKDIR /app

# Optional extra CA certificates (e.g. a corporate TLS proxy), from ../certs.
# Node ignores the system store, so hand them to npm via NODE_EXTRA_CA_CERTS.
COPY --from=certs . /usr/local/share/ca-certificates/
RUN touch /extra-ca.pem; \
    for f in /usr/local/share/ca-certificates/*.crt; do \
      [ -f "$f" ] && cat "$f" >> /extra-ca.pem; \
    done; true

COPY package.json package-lock.json ./
RUN NODE_EXTRA_CA_CERTS=/extra-ca.pem npm ci

COPY . .

EXPOSE 5173

# Dev server; --host is set in vite.config.ts.
CMD ["npm", "run", "dev"]
