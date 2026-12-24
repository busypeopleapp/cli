#!/bin/sh
# Builds the apt and rpm repositories of the Linux packages, signed, as a
# folder of static files that any web server can serve.
#
#   packaging/repository.sh <packages> <repository> <url>
#
#   <packages>     the folder of the deb and rpm packages (dist)
#   <repository>   the folder to write; the packages already in it stay
#   <url>          where it is served, such as https://packages.example.com
#
# GPG_KEY_FILE is the file signing-key.sh writes. The folder holds:
#   busypeople.asc           the public key
#   deb/busypeople.sources   the repository's settings for apt
#   deb/pool, deb/dists      the deb packages and their signed index
#   rpm/busypeople.repo      the repository's settings for dnf
#   rpm                      the signed rpm packages, and their signed index
#
# Needs gpg, apt-ftparchive (apt-utils), createrepo_c and rpmkeys (rpm).
set -eu

packages=$1
out=$2
url=${3%/}
: "${GPG_KEY_FILE:?is missing}"

tmp=$(mktemp -d)
export GNUPGHOME="$tmp/gnupg"
mkdir -m 700 "$GNUPGHOME" "$tmp/rpmdb"
trap 'gpgconf --kill all; rm -rf "$tmp"' EXIT

gpg --batch --quiet --import "$GPG_KEY_FILE"

# sign <gpg options>: signs with the subkey, the only secret key there is.
sign() {
	gpg --batch --quiet --yes --pinentry-mode error --digest-algo SHA256 "$@"
}

mkdir -p "$out/deb/pool" "$out/deb/dists/stable" "$out/rpm"
cp "$packages"/*.deb "$out/deb/pool/"
cp "$packages"/*.rpm "$out/rpm/"
gpg --batch --armor --export > "$out/busypeople.asc"

# dnf refuses an rpm that is not signed with the published key: better here.
rpmkeys --dbpath "$tmp/rpmdb" --import "$out/busypeople.asc"
for rpm in "$out"/rpm/*.rpm; do
	if ! rpmkeys --dbpath "$tmp/rpmdb" --define '_pkgverify_level all' --checksig "$rpm"; then
		echo "$rpm is not signed with the key of $GPG_KEY_FILE" >&2
		exit 1
	fi
done

(
	cd "$out/deb"
	for arch in amd64 arm64; do
		index="dists/stable/main/binary-$arch"
		mkdir -p "$index"
		apt-ftparchive --arch "$arch" packages pool > "$index/Packages"
		gzip -9 -n -k -f "$index/Packages"
	done
	# Release lists the files of the folder: not itself, nor its signatures.
	rm -f dists/stable/Release dists/stable/Release.gpg dists/stable/InRelease
	apt-ftparchive \
		-o APT::FTPArchive::Release::Origin=BusyPeople \
		-o APT::FTPArchive::Release::Label=BusyPeople \
		-o APT::FTPArchive::Release::Suite=stable \
		-o APT::FTPArchive::Release::Codename=stable \
		-o APT::FTPArchive::Release::Architectures="amd64 arm64" \
		-o APT::FTPArchive::Release::Components=main \
		release dists/stable > "$tmp/Release"
	cp "$tmp/Release" dists/stable/Release
	sign --armor --detach-sign --output dists/stable/Release.gpg dists/stable/Release
	sign --clearsign --output dists/stable/InRelease dists/stable/Release
)
cat > "$out/deb/busypeople.sources" <<END
Types: deb
URIs: $url/deb
Suites: stable
Components: main
Signed-By: /etc/apt/keyrings/busypeople.asc
END

createrepo_c --quiet "$out/rpm"
sign --armor --detach-sign --output "$out/rpm/repodata/repomd.xml.asc" "$out/rpm/repodata/repomd.xml"
cat > "$out/rpm/busypeople.repo" <<END
[busypeople]
name=BusyPeople
baseurl=$url/rpm
enabled=1
gpgcheck=1
repo_gpgcheck=1
gpgkey=$url/busypeople.asc
END
