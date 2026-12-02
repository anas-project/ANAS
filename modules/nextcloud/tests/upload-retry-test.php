<?php
declare(strict_types=1);

namespace Sabre\DAV {
    interface ICollection {
        public function createFile($name, $data = null);
        public function createDirectory($name);
        public function getChild($name);
        public function getChildren();
        public function childExists($name);
        public function delete();
        public function getName();
        public function setName($name);
        public function getLastModified();
    }
}
namespace OCP\Files\Storage { interface IStorage {} }
namespace OCA\DAV\Connector\Sabre {
    class Directory {
        public array $chunks = [];
        public bool $failAfterRetry = false;
        public function createFile($name, $data = null) {
            if ($this->failAfterRetry) {
                // The retry commits while the original request is stalled.
                $this->chunks[$name] = 'successful retry';
                throw new \RuntimeException('original request body was truncated');
            }
            $this->chunks[$name] = $data;
            return 'etag';
        }
        public function childExists($name) { return isset($this->chunks[$name]); }
        public function getChild($name) {
            return new class($this, $name) {
                public function __construct(private Directory $parent, private string $name) {}
                public function delete() { unset($this->parent->chunks[$this->name]); }
            };
        }
    }
}
namespace OCA\DAV\Upload { class CleanupService {} }
namespace {
    require $argv[1] ?? '/var/www/html/apps/dav/lib/Upload/UploadFolder.php';
    $directory = new \OCA\DAV\Connector\Sabre\Directory();
    $storage = new class implements \OCP\Files\Storage\IStorage {};
    $folder = new \OCA\DAV\Upload\UploadFolder(
        $directory, new \OCA\DAV\Upload\CleanupService(), $storage, 'test-user'
    );
    $folder->createFile('1', 'first chunk');
    if ($directory->chunks['1'] !== 'first chunk') {
        throw new \RuntimeException('Successful chunk was not written');
    }
    $directory->failAfterRetry = true;
    try {
        $folder->createFile('2', 'incomplete original');
        throw new \LogicException('Original failure was suppressed');
    } catch (\RuntimeException $error) {
        if ($error->getMessage() !== 'original request body was truncated') {
            throw $error;
        }
    }
    if (($directory->chunks['2'] ?? null) !== 'successful retry') {
        throw new \RuntimeException('Late failure deleted the successful retry');
    }
    echo "PASS successful chunk and late-failure retry preservation\n";
}
