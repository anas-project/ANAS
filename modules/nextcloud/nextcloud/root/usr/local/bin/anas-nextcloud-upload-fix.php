<?php
declare(strict_types=1);

// File::put owns its temporary file and removes it on failure. UploadFolder
// must not delete the final chunk, which another request may have committed.
$root = $argv[1] ?? '/var/www/html';
$path = $root . '/apps/dav/lib/Upload/UploadFolder.php';
$original = <<<'PHP'
		try {
			$this->node->createFile($name, $data);
		} catch (\Exception $e) {
			if ($this->node->childExists($name)) {
				$child = $this->node->getChild($name);
				$child->delete();
			}
			throw $e;
		}
PHP;
$replacement = <<<'PHP'
		// File::put cleans up its own partial file. A late failed request must
		// preserve the final chunk committed by a successful retry.
		$this->node->createFile($name, $data);
PHP;
$source = file_get_contents($path);
if ($source === false) {
    throw new RuntimeException('Cannot read Nextcloud UploadFolder');
}
if (substr_count($source, $replacement) === 1 && !str_contains($source, $original)) {
    exit(0);
}
if (substr_count($source, $original) !== 1) {
    throw new RuntimeException('Unsupported Nextcloud UploadFolder implementation');
}
$temporary = tempnam(dirname($path), '.anas-upload-fix-');
if ($temporary === false) {
    throw new RuntimeException('Cannot create Nextcloud upload patch temporary file');
}
try {
    if (file_put_contents($temporary, str_replace($original, $replacement, $source)) === false
        || !chmod($temporary, fileperms($path) & 0777)
        || !chown($temporary, fileowner($path))
        || !chgrp($temporary, filegroup($path))
        || !rename($temporary, $path)
    ) {
        throw new RuntimeException('Cannot patch Nextcloud UploadFolder');
    }
} finally {
    if (file_exists($temporary)) {
        unlink($temporary);
    }
}
echo "Nextcloud upload retry cleanup fixed\n";
