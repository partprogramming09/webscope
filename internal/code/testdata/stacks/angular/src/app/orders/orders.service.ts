import { Injectable } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { environment } from '../../environments/environment';

export interface Order {
  id: number;
  customer_id: number;
  note?: string;
}

export interface CreateOrder {
  customer_id: number;
  note?: string;
}

@Injectable({ providedIn: 'root' })
export class OrdersService {
  constructor(private http: HttpClient) {}

  list() {
    return this.http.get<Order[]>(`${environment.apiUrl}/orders`);
  }

  create(body: CreateOrder) {
    return this.http.post<Order>('/api/orders', body);
  }
}
