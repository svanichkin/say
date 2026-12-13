# What Say's window is built, drawn and looked at with on Linux (scripts/linux.sh):
# Ubuntu 24.04, the oldest GTK and libadwaita it is made for (4.14, 1.5).
FROM ubuntu:24.04
ARG GO=1.27.4
RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
  ca-certificates curl make gcc g++ pkg-config libgtk-4-dev libadwaita-1-dev \
  libgl1-mesa-dev libx11-dev libxcursor-dev libxi-dev libxinerama-dev libxrandr-dev libxxf86vm-dev libxkbcommon-dev \
  libasound2-dev libpulse-dev \
  xvfb xauth dbus dbus-x11 libgl1-mesa-dri librsvg2-common adwaita-icon-theme fonts-cantarell fonts-noto-core imagemagick \
  mutter gsettings-desktop-schemas dconf-gsettings-backend xdotool x11-utils x11vnc novnc websockify \
  && rm -rf /var/lib/apt/lists/*
RUN curl -fsSL https://go.dev/dl/go$GO.linux-$(dpkg --print-architecture).tar.gz | tar -C /usr/local -xz
ENV PATH=/usr/local/go/bin:$PATH GOTOOLCHAIN=local
