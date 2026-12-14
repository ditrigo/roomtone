package com.roomtone.app.ui

import android.content.Context
import com.roomtone.app.R
import com.roomtone.app.data.ApiFailure
import com.roomtone.app.data.ConnectionFailure

fun localizedFailure(context: Context, failure: Throwable): String {
    val resource = when (failure) {
        is ConnectionFailure -> failure.issue.messageId
        is ApiFailure -> failureString(failure.problem.code)
        else -> null
    }
    return resource?.let(context::getString) ?: (failure as? ApiFailure)?.problem?.message
        ?: context.getString(R.string.request_failed)
}

internal fun failureString(code: String): Int? = problemMessages[code]

private val problemMessages = mapOf(
    "pairing_pending" to R.string.pair_pending,
    "pairing_unavailable" to R.string.pair_expired,
    "artwork_invalid" to R.string.catalog_cover_invalid,
    "artwork_too_large" to R.string.catalog_cover_too_large,
    "last_admin" to R.string.last_admin,
    "duplicate_user" to R.string.duplicate_user,
    "engine_user_not_created" to R.string.engine_user_not_created,
    "engine_user_invalid" to R.string.engine_user_invalid,
    "engine_user_exists" to R.string.engine_user_exists,
    "engine_admin_required" to R.string.engine_admin_required,
    "invalid_credentials" to R.string.sign_in_credentials,
    "rate_limited" to R.string.sign_in_rate_limited,
    "account_disabled" to R.string.session_disabled,
    "session_revoked" to R.string.session_revoked,
    "session_expired" to R.string.session_expired,
    "engine_credentials" to R.string.session_library_password,
    "signed_out" to R.string.session_sign_in_again,
    "unauthorized" to R.string.session_sign_in_again,
    "engine_unavailable" to R.string.server_library_unavailable,
    "engine_timeout" to R.string.server_library_unavailable,
    "database_unavailable" to R.string.server_database_unavailable,
    "invalid_audio" to R.string.import_invalid_audio,
    "unsupported_audio" to R.string.import_unsupported_audio,
    "body_too_large" to R.string.import_file_too_large,
    "storage_full" to R.string.import_storage_full,
    "import_unavailable" to R.string.import_unavailable,
    "import_library_unavailable" to R.string.import_library_unavailable,
    "import_busy" to R.string.import_busy,
    "upload_interrupted" to R.string.import_interrupted,
    "forbidden" to R.string.action_forbidden
)
