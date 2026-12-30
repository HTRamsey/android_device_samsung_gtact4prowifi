#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Package and verify the standalone SM-T630 recovery diagnostic."""
import argparse
import hashlib
import os
from pathlib import Path
import subprocess
import tempfile
from zipfile import ZIP_DEFLATED, ZipFile

src = Path(__file__).resolve().parent
parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("--signing-key", required=True, type=Path,
                    help="OTA key prefix, without .x509.pem or .pk8")
variant = parser.add_mutually_exclusive_group()
variant.add_argument("--crash-detail", dest="package_name", action="store_const", const="SM-T630-r4-crash-detail.zip")
variant.add_argument("--ui-detail", dest="package_name", action="store_const", const="SM-T630-r4-screen-check.zip")
variant.add_argument("--startup", dest="package_name", action="store_const", const="SM-T630-r4-startup-report.zip")
variant.add_argument("--identify-startup", dest="package_name", action="store_const", const="00-T630-READ-STARTUP.zip")
variant.add_argument("--framework", dest="package_name", action="store_const", const="01-T630-READ-FRAMEWORK.zip")
variant.add_argument("--watchdog", dest="package_name", action="store_const", const="02-T630-READ-WATCHDOG.zip")
variant.add_argument("--kernel-watchdog", dest="package_name", action="store_const", const="SM-T630-read-watchdog-snapshot.zip")
variant.add_argument("--rpmh", dest="package_name", action="store_const", const="SM-T630-read-rpmh-k4.zip")
variant.add_argument("--watchdog-timer", dest="package_name", action="store_const", const="SM-T630-read-watchdog-timer.zip")
variant.add_argument("--live", dest="package_name", action="store_const", const="03-T630-READ-LIVE.zip")
variant.add_argument("--install-check", dest="package_name", action="store_const", const="04-T630-CHECK-INSTALL.zip")
variant.add_argument("--camera-init", dest="package_name", action="store_const", const="05-T630-CAMERA-INIT.zip")
variant.add_argument("--camera-result", dest="package_name", action="store_const", const="06-T630-CAMERA-RESULT.zip")
variant.add_argument("--display", dest="package_name", action="store_const", const="07-T630-LIVEDISPLAY.zip")
for arg in ("android_tree", "installer", "recovery_certs", "output_dir"):
    parser.add_argument(arg, type=lambda s: Path(s).resolve())
args = parser.parse_args()
package_name = args.package_name or "SM-T630-r4-boot-report.zip"
host = args.android_tree / "out/host/linux-x86"
certificate = Path(f"{args.signing_key}.x509.pem")
private_key = Path(f"{args.signing_key}.pk8")
if not private_key.is_file():
    parser.error(f"Missing key {private_key}")
with ZipFile(args.recovery_certs) as trusted:
    signer = certificate.read_bytes().strip()
    if not any(trusted.read(n).strip() == signer for n in trusted.namelist() if n.endswith(".pem")):
        parser.error("Signing certificate is absent from the target recovery trust store")
proto_dir = args.android_tree / "build/make/tools/releasetools"
meta = "META-INF/com/android/"
binary = "META-INF/com/google/android/update-binary"
args.output_dir.mkdir(parents=True, exist_ok=True)
with ZipFile(args.installer) as ota, ota.open("boot.img") as boot:
    fields = dict(line.split("=", 1) for line in ota.read(meta+"metadata").decode().splitlines())
    if fields["pre-device"] != "gtact4prowifi" or fields["ota-type"] != "BLOCK":
        raise ValueError("not an SM-T630 block installer")
    size = ota.getinfo("boot.img").file_size
    digest = hashlib.file_digest(boot, "sha256").hexdigest()
metadata = "".join(f"{key}={fields[key]}\n" for key in (
    "ota-type", "pre-device", "post-timestamp", "post-security-patch-level", "ota-required-cache"))
proto = ('type: BLOCK\nprecondition { device: "gtact4prowifi" }\n'
         f'postcondition {{ timestamp: {int(fields["post-timestamp"])} '
         f'security_patch_level: "{fields["post-security-patch-level"]}" }}')
metadata_pb = subprocess.run([host/"bin/aprotoc", "--proto_path="+str(proto_dir),
    "--encode=build.tools.releasetools.OtaMetadata", "ota_metadata.proto"],
    input=proto.encode(), stdout=subprocess.PIPE, check=True).stdout

with tempfile.TemporaryDirectory(dir=args.output_dir) as scratch:
    tmp = Path(scratch)
    helper = tmp/"update-binary"
    subprocess.run(["go","build","-trimpath","-buildvcs=false","-ldflags",
        f"-s -w -buildid= -X main.packageName={package_name} -X main.bootDigest={digest} -X main.bootBytes={size}",
        "-o",helper,src/"main.go",src/"events.go",src/"screen.go",src/"startup.go",src/"framework.go",src/"watchdog.go",src/"live.go",src/"install.go",src/"display.go"], check=True,
        env=dict(os.environ, CGO_ENABLED="0", GOARCH="arm64", GOOS="linux", GOTOOLCHAIN="local", GOTELEMETRY="off"))
    payload = {binary: helper.read_bytes(), meta+"metadata": metadata.encode(), meta+"metadata.pb": metadata_pb}
    with ZipFile(tmp/"unsigned.zip","w",ZIP_DEFLATED) as z:
        for name, data in payload.items():
            z.writestr(name,data)
    signed = tmp/package_name
    subprocess.run([args.android_tree/"prebuilts/jdk/jdk21/linux-x86/bin/java",
        "-Djava.library.path="+str(host/"lib64"), "-jar",host/"framework/signapk.jar",
        "-w",certificate,private_key,tmp/"unsigned.zip",signed], check=True)
    with ZipFile(signed) as z, ZipFile(args.recovery_certs) as trusted:
        if z.testzip() or sorted(z.namelist())!=sorted([*payload,meta+"otacert"]):
            raise ValueError("unexpected ZIP contents")
        if any(z.read(name)!=data for name,data in payload.items()):
            raise ValueError("signed contents differ")
        cert=z.read(meta+"otacert")
        if not any(trusted.read(n).strip()==cert.strip() for n in trusted.namelist() if n.endswith(".pem")):
            raise ValueError("signer does not match installed recovery")
        (tmp/"cert.pem").write_bytes(cert)
    raw=signed.read_bytes()
    siglen=int.from_bytes(raw[-6:-4],"little")
    comment=int.from_bytes(raw[-2:],"little")
    if raw[-4:-2]!=b"\xff\xff" or not 6<siglen<=comment<len(raw)-22:
        raise ValueError("invalid recovery signature footer")
    (tmp/"signature.der").write_bytes(raw[-siglen:-6])
    subprocess.run(["openssl","cms","-verify","-binary","-nointern","-noverify","-inform","DER",
        "-in",tmp/"signature.der","-certfile",tmp/"cert.pem","-content","/dev/stdin","-out","/dev/null"],
        input=raw[:-comment-2],check=True)
    print("Verified payload, SM-T630 recovery certificate and whole-file signature.")
    print("Expected installed boot image:",digest,size,"bytes")
    print("Diagnostic:",hashlib.sha256(raw).hexdigest(),signed.name)
    signed.replace(args.output_dir/signed.name)
