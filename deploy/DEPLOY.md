# Deploying the Earth-2 API

1. Build the container: `docker build -f deploy/Dockerfile -t earth2-api .`
2. Run: `docker run -d -p 8080:8080 -v /path/to/world:/data/world earth2-api`
3. Or use systemd unit `deploy/earth2-api.service` on a Tailscale-linked host.
4. API host selection is deferred; candidate hosts: egov-server (100.126.104.81), personal-macbook (100.110.84.32). Confirm before deploying.
5. Fitted countries (FIT.md): put each fit pack in its own directory under `EARTH2_FIT_DIR` (default `fits`), e.g. `-v /path/to/fits:/data/fits -e EARTH2_FIT_DIR=/data/fits`. A Nigeria-sized pack is about 150 MB.
