# Where the checks of a commit run on Linux: Go, and what the sandbox and its
# tests need.
ARG GO
FROM golang:${GO}
RUN apt-get update -qq && apt-get install -y -qq --no-install-recommends bubblewrap netcat-openbsd >/dev/null && rm -rf /var/lib/apt/lists/*
