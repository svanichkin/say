FROM say-linux:e533fb8c
RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends openssh-server && \
    mkdir -p /run/sshd && useradd -m -s /bin/sh say && passwd -d say && \
    rm -f /etc/ssh/ssh_host_* && rm -rf /var/lib/apt/lists/*
COPY sshd_config /etc/ssh/sshd_config
CMD ["sh","-ec","ssh-keygen -A; exec /usr/sbin/sshd -D -e"]
