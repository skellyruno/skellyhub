#pragma once
// SAMPLE INTEGRATION — requires JUCE 7+ and OpenSSL 3.x (OpenSSL::Crypto).
// Replace PUBLIC_KEY_BASE64 with the value printed by `python -m server.cli public-key`.
// Do not paste the server signing *private key* into any distributed VST3.
// This example has NOT been compiled against your particular JUCE plugin projects.

#include <juce_core/juce_core.h>
#include <openssl/evp.h>
#include <memory>

namespace skelly::licensing {

struct Result {
    bool authorized = false;
    bool trial = false;
    juce::int64 expiresAtUtcSeconds = 0;
    juce::String reason;
};

inline bool decodeBase64(juce::String value, juce::MemoryBlock& destination) {
    auto normalized = value.replaceCharacter('-', '+').replaceCharacter('_', '/');
    while (normalized.length() % 4 != 0) normalized += "=";
    juce::MemoryOutputStream stream;
    if (!juce::Base64::convertFromBase64(stream, normalized)) return false;
    destination = juce::MemoryBlock(stream.getData(), stream.getDataSize());
    return true;
}

inline Result verifyFile(const juce::String& productId, const juce::String& publicKeyBase64) {
    Result r;
    const auto base = juce::File::getSpecialLocation(juce::File::userApplicationDataDirectory)
                      .getChildFile("Skelly");
    const auto license = base.getChildFile("Licenses").getChildFile(productId + ".license");
    const auto idFile = base.getChildFile("device_id");
    if (!license.existsAsFile() || !idFile.existsAsFile()) {
        r.reason = "Activate with Skelly Hub to use this plugin";
        return r;
    }
    const auto token = license.loadFileAsString().trim();
    const int split = token.indexOfChar('.');
    if (split <= 0 || token.indexOfChar(split + 1, '.') >= 0) {
        r.reason = "Malformed license file";
        return r;
    }
    juce::MemoryBlock payload, signature, publicKey;
    if (!decodeBase64(token.substring(0, split), payload)
        || !decodeBase64(token.substring(split + 1), signature)
        || !decodeBase64(publicKeyBase64, publicKey)
        || signature.getSize() != 64 || publicKey.getSize() != 32) {
        r.reason = "Invalid license signature encoding";
        return r;
    }
    using KeyPtr = std::unique_ptr<EVP_PKEY, decltype(&EVP_PKEY_free)>;
    using CtxPtr = std::unique_ptr<EVP_MD_CTX, decltype(&EVP_MD_CTX_free)>;
    KeyPtr key(EVP_PKEY_new_raw_public_key(EVP_PKEY_ED25519, nullptr,
               static_cast<const unsigned char*>(publicKey.getData()), publicKey.getSize()), EVP_PKEY_free);
    CtxPtr ctx(EVP_MD_CTX_new(), EVP_MD_CTX_free);
    if (!key || !ctx || EVP_DigestVerifyInit(ctx.get(), nullptr, nullptr, nullptr, key.get()) != 1
        || EVP_DigestVerify(ctx.get(), static_cast<const unsigned char*>(signature.getData()), signature.getSize(),
                            static_cast<const unsigned char*>(payload.getData()), payload.getSize()) != 1) {
        r.reason = "License signature verification failed";
        return r;
    }
    const auto text = juce::String::fromUTF8(static_cast<const char*>(payload.getData()),
                                            static_cast<int>(payload.getSize()));
    const auto doc = juce::JSON::parse(text);
    if (!doc.isObject()) { r.reason = "Invalid signed license JSON"; return r; }
    auto* object = doc.getDynamicObject();
    const auto get = [object](const char* key) { return object->getProperty(juce::Identifier(key)); };
    if (get("iss").toString() != "Skelly Hub" || get("product_id").toString() != productId) {
        r.reason = "License issued for a different product";
        return r;
    }
    if (get("device_id").toString() != idFile.loadFileAsString().trim()) {
        r.reason = "This license belongs to another Skelly Hub device slot";
        return r;
    }
    const auto plan = get("plan").toString();
    if (plan != "paid" && plan != "trial" && plan != "free") {
        r.reason = "Unknown plan type";
        return r;
    }
    const auto expiry = get("expires_at");
    if (plan == "trial" && expiry.isVoid()) {
        r.reason = "Trial license does not include an expiry";
        return r;
    }
    if (expiry.isInt() || expiry.isInt64() || expiry.isDouble()) {
        r.expiresAtUtcSeconds = static_cast<juce::int64>(expiry);
        const auto now = juce::Time::getCurrentTime().toMilliseconds() / 1000;
        if (now >= r.expiresAtUtcSeconds) { r.reason = "License expired"; return r; }
    }
    r.authorized = true;
    r.trial = plan == "trial";
    r.reason = "License verified";
    return r;
}

} // namespace skelly::licensing
