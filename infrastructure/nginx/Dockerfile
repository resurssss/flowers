# API gateway as an image, for Kubernetes (in compose the same files are mounted).
# Build from the repository root:
#
#   docker build -f infrastructure/nginx/Dockerfile -t bloomy-gateway:dev .
#
# nginx.conf and locations/ are the same files as in compose. Inside a cluster
# the entrypoint script below changes the DNS server and the service names.
FROM nginx:1.27.5-alpine
COPY infrastructure/nginx/nginx.conf /etc/nginx/nginx.conf
COPY infrastructure/nginx/locations /etc/nginx/locations
COPY infrastructure/nginx/k8s-entrypoint.sh /docker-entrypoint.d/05-k8s.sh
COPY frontend /usr/share/nginx/html
RUN chmod +x /docker-entrypoint.d/05-k8s.sh
