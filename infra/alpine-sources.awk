# Read the Alpine installed-package database and list sources for copied files.
BEGIN {
    FS = ":"
    OFS = "\t"
    print "package", "version", "architecture", "origin", "commit", "license"
    while ((getline name < packages) > 0) included[name] = 1
    close(packages)
}
/^P:/ { name = $2 }
/^V:/ { version = $2 }
/^A:/ { architecture = $2 }
/^o:/ { origin = $2 }
/^c:/ { commit = $2 }
/^L:/ { license = substr($0, 3) }
/^$/ {
    if (name in included) {
        if (version == "" || origin == "" || length(commit) != 40 || license == "") exit 1
        print name, version, architecture, origin, commit, license
        delete included[name]
    }
    name = version = architecture = origin = commit = license = ""
}
END { for (name in included) exit 1 }
