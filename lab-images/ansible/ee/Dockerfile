FROM quay.io/ansible/creator-ee:latest

USER 0
RUN ansible-galaxy collection install \
      git+https://github.com/ansible-collections/community.general.git \
      --no-deps \
      --force \
    -p /usr/share/ansible/collections
USER 1000
