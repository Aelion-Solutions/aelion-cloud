#!/usr/bin/env node
/**
 * Ed25519 checksum signing and verification utility using Node.js built-in node:crypto.
 *
 * Usage:
 *   node scripts/sign-checksums.mjs --keygen [--out-dir <dir>]
 *   node scripts/sign-checksums.mjs --sign <SHA256SUMS> [--out <SHA256SUMS.sig>] [--key <pem-file>] [--key-env RELEASE_SIGNING_KEY]
 *   node scripts/sign-checksums.mjs --verify <SHA256SUMS> [--sig <SHA256SUMS.sig>] --pub <base64|pem|file>
 *   node scripts/sign-checksums.mjs --print-public-key [--key <pem-file>] [--key-env RELEASE_SIGNING_KEY] [--format base64|pem]
 *   node scripts/sign-checksums.mjs --self-test
 */

import {
  createPrivateKey,
  createPublicKey,
  generateKeyPairSync,
  sign as cryptoSign,
  verify as cryptoVerify,
} from 'node:crypto';
import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import process from 'node:process';

const ED25519_SPKI_PREFIX = Buffer.from('302a300506032b6570032100', 'hex');
const ED25519_PKCS8_PREFIX = Buffer.from('302e020100300506032b657004220420', 'hex');
const ED25519_RAW_KEY_BYTES = 32;
const ED25519_SIG_BYTES = 64;

function printUsage() {
  console.log(`Usage:
  node scripts/sign-checksums.mjs --keygen [--out-dir <dir>]
  node scripts/sign-checksums.mjs --sign <file> [--out <file.sig>] [--key <keyfile>] [--key-env RELEASE_SIGNING_KEY] [--raw]
  node scripts/sign-checksums.mjs --verify <file> [--sig <file.sig>] --pub <base64|pem|file>
  node scripts/sign-checksums.mjs --print-public-key [--key <keyfile>] [--key-env RELEASE_SIGNING_KEY] [--format base64|pem]
  node scripts/sign-checksums.mjs --self-test`);
}

function parseArgs(argv) {
  const opts = {
    mode: '',
    input: '',
    out: '',
    outDir: '',
    sig: '',
    key: '',
    keyEnv: 'RELEASE_SIGNING_KEY',
    pub: '',
    format: 'base64',
    raw: false,
  };

  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i];
    switch (arg) {
      case '--help':
      case '-h':
        opts.mode = 'help';
        break;
      case '--keygen':
        opts.mode = 'keygen';
        break;
      case '--self-test':
        opts.mode = 'self-test';
        break;
      case '--print-public-key':
        opts.mode = 'print-public-key';
        break;
      case '--sign':
        opts.mode = 'sign';
        if (i + 1 < argv.length && !argv[i + 1].startsWith('-')) {
          opts.input = argv[++i];
        }
        break;
      case '--verify':
        opts.mode = 'verify';
        if (i + 1 < argv.length && !argv[i + 1].startsWith('-')) {
          opts.input = argv[++i];
        }
        break;
      case '--out':
      case '-o':
        opts.out = argv[++i] ?? '';
        break;
      case '--out-dir':
        opts.outDir = argv[++i] ?? '';
        break;
      case '--sig':
        opts.sig = argv[++i] ?? '';
        break;
      case '--key':
        opts.key = argv[++i] ?? '';
        break;
      case '--key-env':
        opts.keyEnv = argv[++i] ?? 'RELEASE_SIGNING_KEY';
        break;
      case '--pub':
        opts.pub = argv[++i] ?? '';
        break;
      case '--format':
        opts.format = argv[++i] ?? 'base64';
        break;
      case '--raw':
        opts.raw = true;
        break;
      default:
        if (arg.startsWith('-')) {
          throw new Error(`Unknown option: ${arg}`);
        }
        if (!opts.input) {
          opts.input = arg;
        } else {
          throw new Error(`Unexpected positional argument: ${arg}`);
        }
        break;
    }
  }

  if (!opts.mode && opts.input) {
    opts.mode = 'sign';
  }
  return opts;
}

export function extractRawPublicKeyBase64(publicKey) {
  const der = publicKey.export({ type: 'spki', format: 'der' });
  if (
    der.length !== ED25519_SPKI_PREFIX.length + ED25519_RAW_KEY_BYTES ||
    !der.subarray(0, ED25519_SPKI_PREFIX.length).equals(ED25519_SPKI_PREFIX)
  ) {
    throw new Error('Unexpected Ed25519 SPKI DER encoding');
  }
  return der.subarray(ED25519_SPKI_PREFIX.length).toString('base64');
}

export function parsePrivateKey(rawInput) {
  const trimmed = String(rawInput ?? '').trim();
  if (!trimmed) {
    throw new Error('Private key is empty');
  }

  // Handle escaped newlines commonly used in single-line CI env vars.
  const unescaped = trimmed.includes('\\n') && trimmed.includes('BEGIN')
    ? trimmed.replace(/\\n/g, '\n')
    : trimmed;

  if (unescaped.includes('-----BEGIN')) {
    const key = createPrivateKey({ key: unescaped, format: 'pem' });
    if (key.asymmetricKeyType !== 'ed25519') {
      throw new Error(`Expected ed25519 private key, got ${key.asymmetricKeyType}`);
    }
    return key;
  }

  const decoded = Buffer.from(trimmed.replace(/\s+/g, ''), 'base64');
  const decodedText = decoded.toString('utf8').trim();
  if (decodedText.includes('-----BEGIN')) {
    const key = createPrivateKey({ key: decodedText, format: 'pem' });
    if (key.asymmetricKeyType !== 'ed25519') {
      throw new Error(`Expected ed25519 private key, got ${key.asymmetricKeyType}`);
    }
    return key;
  }

  if (decoded.length === ED25519_RAW_KEY_BYTES) {
    const pkcs8Der = Buffer.concat([ED25519_PKCS8_PREFIX, decoded]);
    return createPrivateKey({ key: pkcs8Der, format: 'der', type: 'pkcs8' });
  }

  const key = createPrivateKey({ key: decoded, format: 'der', type: 'pkcs8' });
  if (key.asymmetricKeyType !== 'ed25519') {
    throw new Error(`Expected ed25519 private key, got ${key.asymmetricKeyType}`);
  }
  return key;
}

export function parsePublicKey(rawInput) {
  const trimmed = String(rawInput ?? '').trim();
  if (!trimmed) {
    throw new Error('Public key is empty');
  }

  const unescaped = trimmed.includes('\\n') && trimmed.includes('BEGIN')
    ? trimmed.replace(/\\n/g, '\n')
    : trimmed;

  if (unescaped.includes('-----BEGIN')) {
    const key = createPublicKey({ key: unescaped, format: 'pem' });
    if (key.asymmetricKeyType !== 'ed25519') {
      throw new Error(`Expected ed25519 public key, got ${key.asymmetricKeyType}`);
    }
    return key;
  }

  const decoded = Buffer.from(trimmed.replace(/\s+/g, ''), 'base64');
  const decodedText = decoded.toString('utf8').trim();
  if (decodedText.includes('-----BEGIN')) {
    const key = createPublicKey({ key: decodedText, format: 'pem' });
    if (key.asymmetricKeyType !== 'ed25519') {
      throw new Error(`Expected ed25519 public key, got ${key.asymmetricKeyType}`);
    }
    return key;
  }

  if (decoded.length === ED25519_RAW_KEY_BYTES) {
    const spkiDer = Buffer.concat([ED25519_SPKI_PREFIX, decoded]);
    return createPublicKey({ key: spkiDer, format: 'der', type: 'spki' });
  }

  const key = createPublicKey({ key: decoded, format: 'der', type: 'spki' });
  if (key.asymmetricKeyType !== 'ed25519') {
    throw new Error(`Expected ed25519 public key, got ${key.asymmetricKeyType}`);
  }
  return key;
}

export function decodeSignature(sigBuffer) {
  if (sigBuffer.length === ED25519_SIG_BYTES) {
    return sigBuffer;
  }
  const text = sigBuffer.toString('utf8').trim().replace(/\s+/g, '');
  const decoded = Buffer.from(text, 'base64');
  if (decoded.length !== ED25519_SIG_BYTES) {
    throw new Error(`Invalid Ed25519 signature length: expected ${ED25519_SIG_BYTES} bytes, got ${decoded.length}`);
  }
  return decoded;
}

function loadPrivateKeyFromOptions(opts) {
  if (opts.key) {
    return parsePrivateKey(readFileSync(opts.key, 'utf8'));
  }
  const envVal = process.env[opts.keyEnv];
  if (!envVal) {
    throw new Error(`No private key provided (set --key <file> or ${opts.keyEnv})`);
  }
  return parsePrivateKey(envVal);
}

function loadPublicKeyFromOptions(opts) {
  const source = opts.pub || process.env.AELION_RELEASE_PUBLIC_KEY || process.env.RELEASE_PUBLIC_KEY || '';
  if (!source) {
    throw new Error('No public key provided (pass --pub <base64|pem|file> or set AELION_RELEASE_PUBLIC_KEY)');
  }
  if (!source.includes('-----BEGIN') && existsSync(source)) {
    return parsePublicKey(readFileSync(source, 'utf8'));
  }
  return parsePublicKey(source);
}

function runKeygen(opts) {
  const { publicKey, privateKey } = generateKeyPairSync('ed25519');
  const privatePem = privateKey.export({ type: 'pkcs8', format: 'pem' }).toString();
  const publicPem = publicKey.export({ type: 'spki', format: 'pem' }).toString();
  const publicBase64 = extractRawPublicKeyBase64(publicKey);

  if (opts.outDir) {
    mkdirSync(opts.outDir, { recursive: true });
    writeFileSync(join(opts.outDir, 'release-signing.key'), privatePem, { mode: 0o600 });
    writeFileSync(join(opts.outDir, 'release-signing.pub.pem'), publicPem, { mode: 0o644 });
    writeFileSync(join(opts.outDir, 'release-signing.pub.b64'), `${publicBase64}\n`, { mode: 0o644 });
    console.log(`Wrote Ed25519 release keypair to ${opts.outDir}`);
    console.log(`Public key (base64, 32-byte raw): ${publicBase64}`);
    return;
  }

  console.log('# Ed25519 Release Signing Keypair');
  console.log('# Store the private key ONLY in GitHub Actions secret RELEASE_SIGNING_KEY.');
  console.log('# Never commit the private key to git.\n');
  console.log('--- PRIVATE KEY (PKCS8 PEM -> secret RELEASE_SIGNING_KEY) ---');
  process.stdout.write(privatePem);
  console.log('\n--- PUBLIC KEY (raw 32-byte base64 -> var RELEASE_PUBLIC_KEY / ldflags) ---');
  console.log(publicBase64);
  console.log('\n--- PUBLIC KEY (SPKI PEM -> openssl / install.sh --pubkey) ---');
  process.stdout.write(publicPem);
}

function runSign(opts) {
  if (!opts.input) {
    throw new Error('Missing input file to sign (e.g. --sign dist/release/SHA256SUMS)');
  }
  const payload = readFileSync(opts.input);
  const privateKey = loadPrivateKeyFromOptions(opts);
  const signature = cryptoSign(null, payload, privateKey);
  const outPath = opts.out || `${opts.input}.sig`;
  mkdirSync(dirname(outPath), { recursive: true });

  if (opts.raw) {
    writeFileSync(outPath, signature);
  } else {
    writeFileSync(outPath, `${signature.toString('base64')}\n`, 'utf8');
  }
  console.log(`Signed ${opts.input} -> ${outPath} (Ed25519)`);
}

function runVerify(opts) {
  if (!opts.input) {
    throw new Error('Missing input file to verify (e.g. --verify dist/release/SHA256SUMS)');
  }
  const sigPath = opts.sig || `${opts.input}.sig`;
  const payload = readFileSync(opts.input);
  const sigBytes = decodeSignature(readFileSync(sigPath));
  const publicKey = loadPublicKeyFromOptions(opts);

  const ok = cryptoVerify(null, payload, publicKey, sigBytes);
  if (!ok) {
    console.error(`Signature verification FAILED for ${opts.input} (${sigPath})`);
    process.exit(1);
  }
  console.log(`Signature verified OK for ${opts.input} (${sigPath})`);
}

function runPrintPublicKey(opts) {
  const privateKey = loadPrivateKeyFromOptions(opts);
  const publicKey = createPublicKey(privateKey);
  if (opts.format === 'pem') {
    process.stdout.write(publicKey.export({ type: 'spki', format: 'pem' }).toString());
    return;
  }
  if (opts.format !== 'base64') {
    throw new Error(`Unsupported --format ${opts.format} (expected base64 or pem)`);
  }
  console.log(extractRawPublicKeyBase64(publicKey));
}

function runSelfTest() {
  const { publicKey, privateKey } = generateKeyPairSync('ed25519');
  const other = generateKeyPairSync('ed25519');

  const privatePem = privateKey.export({ type: 'pkcs8', format: 'pem' }).toString();
  const publicPem = publicKey.export({ type: 'spki', format: 'pem' }).toString();
  const publicB64 = extractRawPublicKeyBase64(publicKey);

  const parsedPrivPem = parsePrivateKey(privatePem);
  const parsedPrivB64Pem = parsePrivateKey(Buffer.from(privatePem, 'utf8').toString('base64'));
  const parsedPubPem = parsePublicKey(publicPem);
  const parsedPubB64 = parsePublicKey(publicB64);

  const sample = Buffer.from(
    'e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855  aelion-panel-v1.0.0-linux-amd64.tar.gz\n',
    'utf8',
  );
  const sig = cryptoSign(null, sample, parsedPrivPem);
  const sig2 = cryptoSign(null, sample, parsedPrivB64Pem);
  if (!sig.equals(sig2)) {
    throw new Error('Self-test failed: base64-wrapped PEM key produced different signature');
  }

  const encodedSig = Buffer.from(`${sig.toString('base64')}\n`, 'utf8');
  const decodedSig = decodeSignature(encodedSig);
  const decodedRaw = decodeSignature(sig);

  if (!cryptoVerify(null, sample, parsedPubB64, decodedSig)) {
    throw new Error('Self-test failed: valid base64 signature rejected with raw base64 pubkey');
  }
  if (!cryptoVerify(null, sample, parsedPubPem, decodedRaw)) {
    throw new Error('Self-test failed: valid raw signature rejected with PEM pubkey');
  }

  const tampered = Buffer.concat([sample, Buffer.from(' ', 'utf8')]);
  if (cryptoVerify(null, tampered, parsedPubB64, decodedSig)) {
    throw new Error('Self-test failed: tampered payload verified unexpectedly');
  }

  const badSig = Buffer.from(decodedSig);
  badSig[0] ^= 0xff;
  if (cryptoVerify(null, sample, parsedPubB64, badSig)) {
    throw new Error('Self-test failed: tampered signature verified unexpectedly');
  }

  if (cryptoVerify(null, sample, other.publicKey, decodedSig)) {
    throw new Error('Self-test failed: wrong public key verified unexpectedly');
  }

  console.log('sign-checksums.mjs self-test passed (Ed25519 keygen, sign, verify, tamper detection).');
}

function main() {
  const opts = parseArgs(process.argv.slice(2));
  switch (opts.mode) {
    case 'help':
    case '':
      printUsage();
      break;
    case 'keygen':
      runKeygen(opts);
      break;
    case 'sign':
      runSign(opts);
      break;
    case 'verify':
      runVerify(opts);
      break;
    case 'print-public-key':
      runPrintPublicKey(opts);
      break;
    case 'self-test':
      runSelfTest();
      break;
    default:
      printUsage();
      process.exit(1);
  }
}

try {
  main();
} catch (error) {
  console.error(`Error: ${error instanceof Error ? error.message : String(error)}`);
  process.exit(1);
}
