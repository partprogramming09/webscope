<?php

namespace App\Http\Requests;

class StoreOrderRequest extends FormRequest
{
    public function rules(): array
    {
        return [
            'customer_id' => ['required'],
            'name' => 'required|string',
        ];
    }
}
