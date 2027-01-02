# registry.gitlab.com/diasso-dev1/diasso-scan, built by our GitLab project from the release
# binaries (bin/linux_amd64/diasso-scan, bin/linux_arm64/diasso-scan), not from source.
#   docker run --rm -u "$(id -u):$(id -g)" -v "$PWD:/src" registry.gitlab.com/diasso-dev1/diasso-scan .
# Reports go to /src/diasso-scan, which is ./diasso-scan on the host.
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
ARG TARGETARCH
LABEL org.opencontainers.image.source="https://github.com/diasso-dev/diasso-scan" \
      org.opencontainers.image.description="Finds the AI models in your code that get shut off, with the file and line. Also lists the AI vendors your code calls." \
      org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.title="Diasso Scan" \
      org.opencontainers.image.vendor="Diasso" \
      org.opencontainers.image.url="https://diasso.dev" \
      org.opencontainers.image.documentation="https://github.com/diasso-dev/diasso-scan/blob/main/docs/install.md" \
      io.artifacthub.package.category="security" \
      io.artifacthub.package.license="MIT" \
      io.artifacthub.package.keywords="model-deprecation,ai-bom,sbom,cyclonedx,subprocessors,vendor-risk,llm,static-analysis" \
      io.artifacthub.package.logo-url="https://diasso.dev/brand/mark-512.png"
COPY bin/linux_${TARGETARCH}/diasso-scan /usr/local/bin/diasso-scan
COPY LICENSE NOTICE /licenses/
WORKDIR /src
ENTRYPOINT ["diasso-scan"]
