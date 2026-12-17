<?php

use App\Http\Controllers\OrderController;
use Illuminate\Support\Facades\Route;

Route::post('orders', [OrderController::class, 'store']);

Route::apiResource('invoices', OrderController::class)->only(['index', 'show']);

Route::resource('products', OrderController::class)->except(['destroy']);

Route::prefix('admin')->group(function () {
    Route::get('orders', [OrderController::class, 'index']);
});

Route::group(['prefix' => 'v1'], function () {
    Route::put('orders/{order}', [OrderController::class, 'update']);
});

Route::controller(OrderController::class)->group(function () {
    Route::get('shipments', 'index');
    Route::delete('shipments/{shipment}', 'destroy');
});

Route::match(['put', 'post'], 'drafts/{draft}', [OrderController::class, 'update']);
Route::match('patch', 'drafts/{draft}/send', [OrderController::class, 'update']);
