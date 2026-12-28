FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends qemu-system-x86 seabios && rm -rf /var/lib/apt/lists/*
ENTRYPOINT ["qemu-system-x86_64","-accel","tcg","-cpu","max","-smp","2","-m","512","-display","none","-monitor","none","-serial","unix:/tmp/console,server=on,wait=off","-drive","file=/disk/chr.img,if=virtio,format=raw","-netdev","user,id=wan,hostfwd=tcp:0.0.0.0:8443-10.0.2.15:443,hostfwd=udp:0.0.0.0:1053-10.0.2.15:53,hostfwd=tcp:0.0.0.0:1053-10.0.2.15:53","-device","virtio-net-pci,netdev=wan"]
