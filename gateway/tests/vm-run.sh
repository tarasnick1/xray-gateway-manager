#!/bin/sh
set -eu
mkdir /rootfs
cd /rootfs
tar xf /src/rootfs.tar
mkdir -p mods proc sys dev tmp
cp /src/vm-init init
chmod +x init
k=$(ls /guest/lib/modules)
depmod -b /guest "$k" 2>/dev/null
i=100
for f in $(for m in tun veth; do modprobe -S "$k" -d /guest --show-depends "$m"; done | awk '/^insmod/ && !seen[$2]++ {print $2}'); do
  echo "$f"
  cp "$f" mods/$i.ko
  i=$((i+1))
done
find . -print0 | cpio --null -o -H newc > /initrd
timeout 80 qemu-system-arm -M virt -cpu "$ARM_CPU" -m 512 -nographic -nodefaults -serial stdio -no-reboot -kernel /guest/boot/vmlinuz-* -initrd /initrd -append 'console=ttyAMA0 rdinit=/init panic=1 quiet random.trust_cpu=on'
