ARG ROOTFS_RELEASE=c36cb070
FROM ghcr.io/iximiuz/labs/rootfs:ubuntu-docker-${ROOTFS_RELEASE}
USER root
COPY --chown=laborant:laborant victoria-guide /home/laborant/victoria-guide
COPY images.tar /opt/victoria-guide/images.tar
RUN chmod 0644 /opt/victoria-guide/images.tar && chmod 0755 /home/laborant/victoria-guide/iximiuz/start-lab.sh
USER laborant
